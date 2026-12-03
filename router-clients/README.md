# AMI Router clients

Clients for the [AMI Router](../router/README.md)'s HTTP API in Go, Python, TypeScript and Rust. Each one is small and has the same shape:

- **One method per endpoint:** search, scrape, crawl, answer, research, plus streamed answer and research, and providers.
- **`provider` and `raw`** work on every call, as in the API.
- **Errors carry the router's reply.** When every provider fails, the error has the HTTP status, the message and the failed `attempts`.
- **A long crawl or research job is an error of its own** (pending), with the job's `id` and `provider`. The job keeps running at the provider; pass both back as `resume_id` and `provider` to collect it instead of paying for a new one.
- **A stream that fails partway** ends with an error after the chunks that arrived.

| Language | Folder | Dependencies |
|---|---|---|
| Go | [`go/amirouter`](go/amirouter) | none (part of this module) |
| Python 3.9+ | [`python`](python) | none |
| TypeScript and JavaScript (Node 18+, Deno, Bun, browsers) | [`typescript`](typescript) | none at runtime |
| Rust | [`rust`](rust) | `ureq`, `serde`, `serde_json` |

## Go

`amirouter.Client` implements every interface in the `ami` package, so the router can stand in for any provider in this SDK.

```bash
go get github.com/tbdsux/ami-sdk/router-clients/go/amirouter
```

```go
router := amirouter.New(ami.Config{APIKey: os.Getenv("AMI_KEY"), BaseURL: "http://127.0.0.1:8090"})

res, err := router.Search(ctx, ami.SearchRequest{Query: "go generics", Limit: 5})

// Skip the routing order, and ask for the provider's original response.
res, err = router.Search(ctx, ami.SearchRequest{
	Query:   "go generics",
	Options: &amirouter.Options{Provider: "exa", Raw: true},
})

report, err := router.Research(ctx, ami.ResearchRequest{Query: "state of WebAssembly"})
var pending *ami.PendingError
if errors.As(err, &pending) {
	report, err = router.Research(ctx, ami.ResearchRequest{
		ResumeID: pending.ID,
		Options:  &amirouter.Options{Provider: pending.Provider},
	})
}

for chunk, err := range router.AnswerStream(ctx, ami.AnswerRequest{Query: "what is htmx?"}) {
	if err != nil {
		return err
	}

	fmt.Print(chunk.Text)
}
```

`Raw` is the router's reply, which also names the provider that served the call and the `attempts` that failed first. When every provider fails, the error is an `*ami.APIError` whose `Body` is that reply.

## Python

```bash
pip install "git+https://github.com/tbdsux/ami-sdk#subdirectory=router-clients/python"
```

```python
from ami_router import Client, Pending, RouterError

router = Client("ami_...", base_url="http://127.0.0.1:8090")

res = router.search("go generics", limit=5)
res = router.search("go generics", provider="exa", raw=True)

try:
    report = router.research("state of WebAssembly")
except Pending as e:
    report = router.research(resume_id=e.id, provider=e.provider)
except RouterError as e:
    print(e.status, e.body["attempts"])

for chunk in router.answer_stream("what is htmx?"):
    print(chunk.get("text", ""), end="")
```

Replies are the router's JSON as dicts, and the router leaves out empty fields, so read them with `.get`. `Client(..., timeout=30)` limits each socket read, in seconds; by default it waits as long as the router does.

## TypeScript

It isn't on npm yet. Build it in a checkout, then install the folder from your project:

```bash
cd router-clients/typescript && npm ci && npm run build
```

```bash
npm install /path/to/ami-sdk/router-clients/typescript
```

The package is ESM with its own type declarations, built by [tsdown](https://tsdown.dev). Reply, chunk and option types are exported, such as `SearchReply`, `Chunk` and `Options`.

```ts
import { Client, PendingError, type AnswerReply } from "ami-router";

const router = new Client({ apiKey: "ami_...", baseURL: "http://127.0.0.1:8090" });

let res = await router.search("go generics", { limit: 5 });
res = await router.search("go generics", { provider: "exa", raw: true });

let report: AnswerReply;
try {
  report = await router.research("state of WebAssembly");
} catch (e) {
  if (!(e instanceof PendingError)) throw e;
  report = await router.research("", { resumeId: e.id, provider: e.provider });
}

for await (const chunk of router.answerStream("what is htmx?")) {
  process.stdout.write(chunk.text ?? "");
}
```

Every options object also takes an `AbortSignal` as `signal`. Pass `fetch` to the constructor to use your own.

## Rust

```toml
[dependencies]
ami-router = { git = "https://github.com/tbdsux/ami-sdk" }
```

```rust
use ami_router::{Client, Error, Request};

let router = Client::new("http://127.0.0.1:8090", "ami_...");

let res = router.search(&Request { query: "go generics".into(), limit: 5, ..Default::default() })?;

let req = Request { query: "state of WebAssembly".into(), ..Default::default() };
let report = match router.research(&req) {
    Err(Error::Pending { provider, id }) => {
        router.research(&Request { resume_id: id, provider, ..Default::default() })?
    }
    other => other?,
};

for chunk in router.answer_stream(&Request { query: "what is htmx?".into(), ..Default::default() })? {
    print!("{}", chunk?.text);
}
```

The client blocks; from async code, call it inside `spawn_blocking`.

## Develop

Each client's tests run against a fake router:

```bash
go test ./router-clients/...
```

```bash
cd router-clients/python && python3 -m unittest
```

```bash
cd router-clients/typescript && npm ci && npm test
```

```bash
cd router-clients/rust && cargo test
```
