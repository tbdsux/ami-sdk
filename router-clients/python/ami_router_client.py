"""Client for the AMI Router's HTTP API. Standard library only.

    from ami_router_client import Client

    router = Client("ami_...", base_url="http://127.0.0.1:8090")
    res = router.search("go generics", limit=5)
    for r in res.get("results", []):
        print(r["title"], r["url"])

Every method returns the router's JSON reply as a dict: see the router's README
for its fields. Empty fields are left out, so read them with ``.get``. ``provider`` and ``raw`` work on every call except ``providers``.
"""

import json
import urllib.error
import urllib.request

__all__ = ["Client", "RouterError", "Pending"]


class RouterError(Exception):
    """A request the router could not serve.

    ``status`` is the HTTP status (200 for a stream that failed partway), and
    ``body`` the router's reply, with ``error`` and the failed ``attempts``.
    """

    def __init__(self, status, body):
        super().__init__(f"ami router: {body.get('error') or body}")
        self.status = status
        self.body = body


class Pending(RouterError):
    """A crawl or research job that outlasted the router's long timeout.

    The job keeps running at the provider. Collect it later, without paying
    for a new one: ``router.research(resume_id=e.id, provider=e.provider)``.
    """

    def __init__(self, body):
        super().__init__(202, {"error": f"job {body.get('id')} still running at {body.get('provider')}", **body})
        self.id = body.get("id")
        self.provider = body.get("provider")


class Client:
    """Calls one router with one API key from its dashboard.

    ``timeout`` is in seconds and applies to each socket read; None waits as
    long as the router does (up to its long timeout for crawl and research).
    """

    def __init__(self, api_key, base_url="http://127.0.0.1:8090", timeout=None):
        self.api_key = api_key
        self.base_url = base_url.rstrip("/")
        self.timeout = timeout

    def search(self, query, limit=0, *, provider="", raw=False):
        """POST /v1/search: ``results``."""
        return self._post("search", query=query, limit=limit, provider=provider, raw=raw)

    def scrape(self, url, *, provider="", raw=False):
        """POST /v1/scrape: ``page``."""
        return self._post("scrape", url=url, provider=provider, raw=raw)

    def crawl(self, url="", limit=0, *, resume_id="", provider="", raw=False):
        """POST /v1/crawl: ``pages`` and ``id``. Raises Pending for a long job."""
        return self._post("crawl", url=url, limit=limit, resume_id=resume_id, provider=provider, raw=raw)

    def answer(self, query, *, provider="", raw=False):
        """POST /v1/answer: ``content`` and ``citations``."""
        return self._post("answer", query=query, provider=provider, raw=raw)

    def research(self, query="", *, resume_id="", provider="", raw=False):
        """POST /v1/research: ``content``, ``citations`` and ``id``. Raises Pending for a long job."""
        return self._post("research", query=query, resume_id=resume_id, provider=provider, raw=raw)

    def answer_stream(self, query, *, provider="", raw=False):
        """Yields the chunks of a streamed answer: ``text``, ``citations``, ``provider``."""
        return self._stream("answer", query=query, provider=provider, raw=raw)

    def research_stream(self, query="", *, resume_id="", provider="", raw=False):
        """Yields the chunks of a streamed report: ``text``, ``citations``, ``id``, ``provider``."""
        return self._stream("research", query=query, resume_id=resume_id, provider=provider, raw=raw)

    def providers(self):
        """GET /v1/providers: the routing order for each endpoint."""
        with self._open("GET", "/v1/providers") as resp:
            return _check(_parse(resp.read()), resp.status)

    def _open(self, method, path, body=None):
        data = None if body is None else json.dumps(body).encode()
        req = urllib.request.Request(self.base_url + path, data=data, method=method)
        req.add_header("Authorization", f"Bearer {self.api_key}")
        if data is not None:
            req.add_header("Content-Type", "application/json")
        try:
            return urllib.request.urlopen(req, timeout=self.timeout)
        except urllib.error.HTTPError as e:
            with e:  # closes the connection
                raise RouterError(e.code, _parse(e.read())) from None

    def _post(self, endpoint, **body):
        with self._open("POST", f"/v1/{endpoint}", body) as resp:
            return _check(_parse(resp.read()), resp.status)

    def _stream(self, endpoint, **body):
        with self._open("POST", f"/v1/{endpoint}", {**body, "stream": True}) as resp:
            # A job still pending before the first chunk comes back as plain JSON.
            if resp.headers.get_content_type() != "text/event-stream":
                _check(_parse(resp.read()), resp.status)
                return

            for event, data in _events(resp):
                if event == "done":
                    _check(json.loads(data), 200)
                    return
                yield json.loads(data)

            # The router ends every stream it finishes with the done event.
            raise RouterError(resp.status, {"error": "stream ended before the done event"})


def _check(body, status=200):
    """Raises the failure a 2xx reply or stream event reports, else returns it."""
    if body.get("pending"):
        raise Pending(body)
    if body.get("error"):
        raise RouterError(status, body)
    return body


def _parse(raw):
    """A reply as a dict, even when a proxy in front sent HTML or JSON that isn't an object."""
    try:
        body = json.loads(raw)
    except ValueError:
        body = None
    if isinstance(body, dict):
        return body
    # An empty body is an error too: {"error": ""} would pass _check as a reply.
    return {"error": raw.decode(errors="replace") or "empty reply"}


def _events(resp):
    """Yields (event, data) for each server-sent event, data lines joined by newlines per the SSE spec."""
    event, data = "", []
    for line in resp:
        line = line.decode().rstrip("\r\n")
        if line.startswith("event:"):
            event = line[6:].strip()
        elif line.startswith("data:"):
            data.append(line[5:].removeprefix(" "))
        elif not line:
            if data:
                yield event, "\n".join(data)
            event, data = "", []
    # Like the Go SDK's reader, a last event without its blank line still counts.
    if data:
        yield event, "\n".join(data)
