# ami-router-client

Rust client for the [AMI Router](https://github.com/tbdsux/ami-sdk/tree/main/router#readme). The router puts one HTTP API in front of many web search, scrape and research providers: it tries them in the order you set, and falls back to the next one when a provider fails.

A blocking client built on `ureq` and `serde`. From async code, clone the client (cheap: clones share one connection pool) into `spawn_blocking`. For timeouts, a proxy or TLS settings, pass your own `ureq::Agent` to `Client::with_agent`.

## Install

```bash
cargo add ami-router-client
```

## Use

Create an API key in the router's dashboard, then:

```rust
use ami_router_client::{Client, Request};

let router = Client::new("http://127.0.0.1:8090", "ami_...");

let res = router.search(&Request { query: "go generics".into(), limit: 5, ..Default::default() })?;
for r in res.results {
    println!("{} {}", r.title, r.url);
}

// Skip the routing order, and include the provider's original response.
let req = Request { query: "go generics".into(), provider: "exa".into(), raw: true, ..Default::default() };
let res = router.search(&req)?;

for chunk in router.answer_stream(&Request { query: "what is htmx?".into(), ..Default::default() })? {
    print!("{}", chunk?.text);
}
```

Every method takes a `Request`, the router's JSON body; each endpoint reads the fields it needs. Every reply is a `Response`, with fields that don't apply left empty. The [router's README](https://github.com/tbdsux/ami-sdk/tree/main/router#responses) describes them.

| Method | Endpoint | Reads | Fills |
|---|---|---|---|
| `search` | `POST /v1/search` | `query`, `limit` | `results` |
| `scrape` | `POST /v1/scrape` | `url` | `page` |
| `crawl` | `POST /v1/crawl` | `url`, `limit`, `resume_id` | `pages`, `id` |
| `answer` | `POST /v1/answer` | `query` | `content`, `citations` |
| `research` | `POST /v1/research` | `query`, `resume_id` | `content`, `citations`, `id` |
| `answer_stream` | `POST /v1/answer`, streamed | `query` | a `Stream` of `Chunk`s |
| `research_stream` | `POST /v1/research`, streamed | `query`, `resume_id` | a `Stream` of `Chunk`s |
| `providers` | `GET /v1/providers` | | the routing order for each endpoint |

Every method also reads `provider` and `raw`. Every `Response` has `provider`, the one that served the call, and `attempts`, the ones that failed first.

## Errors

- **`Error::Router`** means the router couldn't serve the request, with the HTTP `status`, the `message` and the failed `attempts`.
- **`Error::Pending`** means a crawl or research job outlasted the router's long timeout. The job keeps running at the provider, so collect it later instead of paying for a new one:

  ```rust
  use ami_router_client::Error;

  let req = Request { query: "state of WebAssembly".into(), ..Default::default() };
  let report = match router.research(&req) {
      Err(Error::Pending { provider, id }) => {
          router.research(&Request { resume_id: id, provider, ..Default::default() })?
      }
      other => other?,
  };
  ```

- **`Error::Transport`** means the request didn't reach the router, or its reply couldn't be read.
- **A stream that fails partway** yields `Error::Router` with status 200, after the chunks that arrived. One cut off before the router finishes it yields `Error::Transport` with an `UnexpectedEof` I/O error.

## Develop

The tests run against a fake router:

```bash
cargo test
```

## License

[MIT](LICENSE)
