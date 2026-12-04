# @tbdhdev/ami-router-client

TypeScript and JavaScript client for the [AMI Router](https://github.com/tbdsux/ami-sdk/tree/main/router#readme). The router puts one HTTP API in front of many web search, scrape and research providers: it tries them in the order you set, and falls back to the next one when a provider fails.

No runtime dependencies. It runs wherever there's a global `fetch`: Node 18 or later, Deno, Bun and browsers. The package is ESM and includes its type declarations.

## Install

```bash
npm install @tbdhdev/ami-router-client
```

## Use

Create an API key in the router's dashboard, then:

```ts
import { Client } from "@tbdhdev/ami-router-client";

const router = new Client({ apiKey: "ami_...", baseURL: "http://127.0.0.1:8090" });

const { results = [] } = await router.search("go generics", { limit: 5 });
for (const r of results) console.log(r.title, r.url);

// Skip the routing order, and include the provider's original response.
await router.search("go generics", { provider: "exa", raw: true });

for await (const chunk of router.answerStream("what is htmx?")) {
  process.stdout.write(chunk.text ?? "");
}
```

Replies are the router's JSON, typed: the [router's README](https://github.com/tbdsux/ami-sdk/tree/main/router#responses) describes the fields. The router leaves out empty fields, so most of them are optional.

| Method | Endpoint | Resolves to |
|---|---|---|
| `search(query, { limit })` | `POST /v1/search` | `SearchReply`: `results` |
| `scrape(url)` | `POST /v1/scrape` | `ScrapeReply`: `page` |
| `crawl(url, { limit, resumeId })` | `POST /v1/crawl` | `CrawlReply`: `pages`, `id` |
| `answer(query)` | `POST /v1/answer` | `AnswerReply`: `content`, `citations` |
| `research(query, { resumeId })` | `POST /v1/research` | `AnswerReply`: `content`, `citations`, `id` |
| `answerStream(query)` | `POST /v1/answer`, streamed | an async generator of `Chunk`: `text`, `citations` |
| `researchStream(query, { resumeId })` | `POST /v1/research`, streamed | an async generator of `Chunk`: `text`, `citations`, `id` |
| `providers()` | `GET /v1/providers` | the routing order for each endpoint |

Every options object also takes `provider`, `raw` and an `AbortSignal` as `signal`. Every reply has `provider`, the one that served the call, and `attempts`, the ones that failed first. Pass `fetch` to the constructor to use your own, for example to add retries.

## Errors

- **`RouterError`** means the router couldn't serve the request. `e.status` is the HTTP status, and `e.body` is the router's reply, with `error` and the failed `attempts`.
- **`PendingError`**, a subclass, means a crawl or research job outlasted the router's long timeout. The job keeps running at the provider, so collect it later instead of paying for a new one:

  ```ts
  import { PendingError, type AnswerReply } from "@tbdhdev/ami-router-client";

  let report: AnswerReply;
  try {
    report = await router.research("state of WebAssembly");
  } catch (e) {
    if (!(e instanceof PendingError)) throw e;
    report = await router.research("", { resumeId: e.id, provider: e.provider });
  }
  ```

- **A stream that fails partway,** or is cut off before the router finishes it, throws `RouterError` with status 200, after the chunks that arrived.

## Develop

Needs Node 22.18 or later, which runs the tests straight from the `.ts` files. The tests run against a fake router.

```bash
npm ci
npm test       # type-check, then test
npm run build  # bundle into dist/ with tsdown
```

## License

[MIT](LICENSE)
