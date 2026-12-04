# AMI Router clients

Clients for the [AMI Router](../router/README.md)'s HTTP API in Go, Python, TypeScript and Rust. Each one is small and has the same shape:

- **One method per endpoint:** search, scrape, crawl, answer, research, plus streamed answer and research, and providers.
- **`provider` and `raw`** work on every call, as in the API.
- **Errors carry the router's reply.** When every provider fails, the error has the HTTP status, the message and the failed `attempts`.
- **A long crawl or research job is an error of its own** (pending), with the job's `id` and `provider`. The job keeps running at the provider; pass both back as `resume_id` and `provider` to collect it instead of paying for a new one.
- **A stream that fails partway** ends with an error after the chunks that arrived.

| Language | Package | Dependencies |
|---|---|---|
| Go | [`amirouter`](go/amirouter/README.md), in this module | none |
| Python 3.9+ | [`ami-router-client`](python/README.md) on PyPI | none |
| TypeScript and JavaScript (Node 18+, Deno, Bun, browsers) | [`@tbdhdev/ami-router-client`](typescript/README.md) on npm | none at runtime |
| Rust | [`ami-router-client`](rust/README.md) on crates.io | `ureq`, `serde`, `serde_json` |

Each client's README covers installing, using and testing it. All of them are MIT licensed; the Python, TypeScript and Rust folders carry their own copy of the license, since each is published on its own.

## Publish

Bump the version in the package's manifest first. For Python, use `uv version <new version>`, which keeps `uv.lock` in step.

```bash
cd router-clients/python && uv build --clear && uv publish
```

```bash
cd router-clients/typescript && npm publish
```

```bash
cd router-clients/rust && cargo publish
```

The Go client is published by tagging the repository, like the rest of the SDK.
