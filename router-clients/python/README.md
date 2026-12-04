# ami-router-client

Python client for the [AMI Router](https://github.com/tbdsux/ami-sdk/tree/main/router#readme). The router puts one HTTP API in front of many web search, scrape and research providers: it tries them in the order you set, and falls back to the next one when a provider fails.

Standard library only. Python 3.9 or later.

## Install

```bash
pip install ami-router-client
```

Or straight from GitHub:

```bash
pip install "git+https://github.com/tbdsux/ami-sdk#subdirectory=router-clients/python"
```

## Use

Create an API key in the router's dashboard, then:

```python
from ami_router_client import Client, Pending, RouterError

router = Client("ami_...", base_url="http://127.0.0.1:8090")

res = router.search("go generics", limit=5)
for r in res.get("results", []):
    print(r["title"], r["url"])

# Skip the routing order, and include the provider's original response.
res = router.search("go generics", provider="exa", raw=True)

for chunk in router.answer_stream("what is htmx?"):
    print(chunk.get("text", ""), end="")
```

Replies are the router's JSON as dicts; the [router's README](https://github.com/tbdsux/ami-sdk/tree/main/router#responses) lists the fields. The router leaves out empty fields, so read them with `.get`.

| Method | Endpoint | Reply |
|---|---|---|
| `search(query, limit=0)` | `POST /v1/search` | `results` |
| `scrape(url)` | `POST /v1/scrape` | `page` |
| `crawl(url="", limit=0, *, resume_id="")` | `POST /v1/crawl` | `pages`, `id` |
| `answer(query)` | `POST /v1/answer` | `content`, `citations` |
| `research(query="", *, resume_id="")` | `POST /v1/research` | `content`, `citations`, `id` |
| `answer_stream(query)` | `POST /v1/answer`, streamed | yields chunks: `text`, `citations` |
| `research_stream(query="", *, resume_id="")` | `POST /v1/research`, streamed | yields chunks: `text`, `citations`, `id` |
| `providers()` | `GET /v1/providers` | the routing order for each endpoint |

Every method but `providers` also takes the keyword arguments `provider=` and `raw=`. Every reply has `provider`, the one that served the call, and `attempts`, the ones that failed first.

`Client(..., timeout=30)` limits each socket read, in seconds. By default it waits as long as the router does, which for crawl and research is the router's long timeout (600 s unless changed).

## Errors

- **`RouterError`** means the router couldn't serve the request. `e.status` is the HTTP status, and `e.body` is the router's reply, with `error` and the failed `attempts`.
- **`Pending`**, a subclass, means a crawl or research job outlasted the router's long timeout. The job keeps running at the provider, so collect it later instead of paying for a new one:

  ```python
  try:
      report = router.research("state of WebAssembly")
  except Pending as e:
      report = router.research(resume_id=e.id, provider=e.provider)
  ```

- **A stream that fails partway,** or is cut off before the router finishes it, raises `RouterError` with status 200, after the chunks that arrived.

## Develop

The project is managed with [uv](https://docs.astral.sh/uv/). The tests run against a fake router:

```bash
uv run python -m unittest -v
```

Change the version with `uv version`, which updates `uv.lock` too:

```bash
uv version 0.2.0
```

Build the wheel and sdist into `dist/`:

```bash
uv build
```

## License

[MIT](LICENSE)
