# AMI Router

One HTTP API in front of every provider in the SDK. You save provider keys in a dashboard, choose which provider goes first for each endpoint, and your apps call the router with their own API key. When a provider fails, the router tries the next one.

Built with [PocketBase](https://pocketbase.io), which stores the admin account, provider keys, API keys, routing order and request logs in `pb_data/`. The dashboard uses htmx, Tailwind and [Basecoat](https://basecoatui.com), a port of shadcn/ui to plain HTML.

## Run it

```bash
cd router
go run . serve
```

On first start the server prints a setup link and tries to open it. The link works for 30 minutes; restart the server for a new one. The setup page creates the admin account and asks for the starting settings:

- **Fall back when a provider fails:** try the next provider in the routing order. On by default.
- **Timeout:** for search, scrape and answer. Default 120 s.
- **Long timeout:** for crawl and research. Default 600 s. Slower jobs return a resume ID instead of failing.
- **Keep request logs for:** default 30 days. Old logs are deleted every night at 03:00, along with setup links that expired more than that many days ago.

Then, in the dashboard:

1. **Providers:** save keys for the providers you use. Saved keys are never sent back to the browser.
2. **Routing:** order the providers for each endpoint, or turn one off for a single endpoint (for example, TinyFish research costs $2 per run).
3. **API keys:** create a key for each app. The key is shown once; only its SHA-256 hash is stored.
4. **Playground:** try a request without writing code.
5. **Users** (admins only): create a setup link for each person and send it to them yourself; they pick their own password. A link works once and lasts 7 days. Use **Reset password** to make one for a forgotten password.

Everyone changes their own email and password on the **Account** page: click your email at the bottom of the sidebar. **Sign out** signs you out on every device, and an admin also out of the PocketBase admin at `/_/`.

There are two roles. Members can do steps 1 to 4. Admins can also manage users and settings, and open the PocketBase admin at `/_/` with the same login. Use the PocketBase admin for backups and rate limits. Setup turns on PocketBase's rate limiter, with a limit of 5 dashboard sign-ins a minute per IP.

To listen somewhere else, use `go run . serve --http 0.0.0.0:8090`, or `serve yourdomain.com` for automatic HTTPS.

## Run with Docker

```bash
cd router
docker compose up -d
docker compose logs router
```

The logs show the setup link. On a remote server, replace `localhost` in the link with the server's address. If the link expires before you use it, `docker compose restart router` prints a new one.

- **Data** is kept in the `pb_data` volume, so it survives `docker compose down` and image rebuilds. `docker compose down -v` deletes it. Back it up from the Backups page in the PocketBase admin, or copy the volume while the container is stopped.
- **Updating:** `docker compose up -d --build` rebuilds the image from your checkout and restarts the container.
- **Building without Compose:** the image builds from the repository root, because the router uses the SDK in the parent folder: `docker build -f router/Dockerfile -t ami-router .`
- **Building for another architecture,** such as an amd64 server from an Apple Silicon Mac, cross-compiles without emulation: `docker buildx build --platform linux/amd64 -f router/Dockerfile -t ami-router .`
- **Port:** Compose publishes 8090 on every interface. Set `AMI_PORT=127.0.0.1:8090` in `router/.env` to reach it only from the host, behind a reverse proxy.
- **The container** runs as a non-root user (uid 10001) with a read-only root filesystem and no capabilities, listens on port 8090, and reports its health from `/api/health`. Only `/pb_data` and `/tmp` are writable. Docker keeps the last 30 MB of its logs.

### HTTPS

Put the router behind a reverse proxy that handles TLS, such as Caddy or nginx, and configure it as follows:

- **Forward `X-Forwarded-Proto: https`,** so the session cookie is marked secure.
- **Add `X-Forwarded-For` under "Trusted IP proxy headers"** in the PocketBase admin's Application settings. Otherwise every visitor shares the proxy's IP, so the sign-in limit of 5 a minute applies to everyone together.
- **Raise the proxy's read timeout above the router's long timeout** (600 s by default) for crawl and research. nginx gives up after 60 s by default.
- **Don't buffer streams.** The router sends `X-Accel-Buffering: no`, which tells nginx not to buffer them. Other proxies may need buffering turned off by hand.

## API

Every endpoint takes a JSON body and an `Authorization: Bearer <key>` header.

There are clients for Go, Python, TypeScript and Rust in [`router-clients/`](../router-clients/README.md).

```bash
curl http://127.0.0.1:8090/v1/search \
  -H "Authorization: Bearer $AMI_KEY" \
  -H "Content-Type: application/json" \
  -d '{"query": "go generics", "limit": 5}'
```

| Endpoint | Required | Optional |
|---|---|---|
| `POST /v1/search` | `query` | `limit` |
| `POST /v1/scrape` | `url` | |
| `POST /v1/crawl` | `url` | `limit`, `resume_id` |
| `POST /v1/answer` | `query` | `stream` |
| `POST /v1/research` | `query` | `stream`, `resume_id` |
| `GET /v1/providers` | | |

Every POST endpoint also takes:

- `provider`: use only this provider, skipping the routing order. It must be enabled for that endpoint.
- `raw`: include the provider's original response as `raw`.

`GET /v1/providers` returns the routing order for each endpoint, for example `{"search": ["serper", "exa"], ...}`.

### Responses

Every response is one JSON object. Fields that don't apply to the endpoint are left out.

```json
{
  "provider": "serper",
  "attempts": [{"provider": "exa", "error": "exa: HTTP 429: ..."}],
  "results": [{"title": "...", "url": "...", "snippet": "...", "content": "..."}]
}
```

| Field | Endpoint |
|---|---|
| `provider` | The provider that served the request. |
| `attempts` | Providers that failed first, with their errors. Present on success too. |
| `results` | search |
| `page` (`url`, `title`, `content`) | scrape |
| `pages`, `id` | crawl |
| `content`, `citations` (`title`, `url`) | answer, research |
| `id` | research: the provider's job ID |
| `error` | Any failed request. |

| Status | Meaning |
|---|---|
| 200 | A provider served the request. |
| 202 | The crawl or research job is still running at the provider: `{"pending": true, "id": "...", "provider": "..."}`. |
| 400 | The request is missing a field, or `provider` isn't enabled for the endpoint. |
| 401 | Missing or wrong API key. |
| 502 | Every provider failed. `attempts` lists why. |
| 503 | No provider is enabled for the endpoint. |
| 504 | The request ran past its timeout. |

### Long jobs

When a crawl or research job outlasts the long timeout, you get a 202 with the job's `id`. The job keeps running at the provider, so collect it later instead of paying for a new one:

```json
{"resume_id": "<id>", "provider": "<provider>"}
```

The router never falls back to another provider after a job has started, since that would pay for it twice.

### Streaming

Set `"stream": true` on `/v1/answer` or `/v1/research` to get [server-sent events](https://developer.mozilla.org/en-US/docs/Web/API/Server-sent_events). Only providers that can stream are used. Each event is a chunk:

```
data: {"provider": "exa", "text": "Go was created at Google ", "citations": [...]}
```

The stream ends with an `event: done` whose data has the same shape as a normal response: `provider`, `attempts` and, if the stream failed partway, `error`. The router falls back to the next provider only before the first chunk is sent. If every provider fails before sending anything, you get a normal JSON error response with its status code instead of a stream.

## Not included

- **Provider-specific options:** each provider's `Options` types aren't exposed through the API.
- **Load balancing:** routing is strict priority order, not round-robin.
- **Per-key quotas or limits:** add rate-limit rules for `/v1/` in the PocketBase admin instead.
- **Encrypted keys:** provider keys are stored in plain text in `pb_data/data.db`, readable only by superusers through PocketBase. Protect that file like a secrets store.

## Develop

```bash
go test ./...
```

The tests run the API against fake provider servers. The style lint in the repository root (`go test ./internal/lint` from there) checks this module's files too.
