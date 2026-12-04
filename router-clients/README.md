# AMI Router clients

Clients for the [AMI Router](../router/README.md)'s HTTP API in Go, Python, TypeScript and Rust. Each one is small and has the same shape:

- **One method per endpoint:** search, scrape, crawl, answer, research, plus streamed answer and research, and providers.
- **`provider` and `raw`** work on every call, as in the API.
- **Errors carry the router's reply.** When every provider fails, the error has the HTTP status, the message and the failed `attempts`.
- **A long crawl or research job is an error of its own** (pending), with the job's `id` and `provider`. The job keeps running at the provider; pass both back as `resume_id` and `provider` to collect it instead of paying for a new one.
- **A stream that fails partway** ends with an error after the chunks that arrived.

| Language | Package | Dependencies |
|---|---|---|
| Go | [`amirouter`](go/amirouter/README.md), in its own module `github.com/tbdsux/ami-sdk/router-clients/go` | the SDK |
| Python 3.9+ | [`ami-router-client`](python/README.md) on PyPI | none |
| TypeScript and JavaScript (Node 18+, Deno, Bun, browsers) | [`@tbdhdev/ami-router-client`](typescript/README.md) on npm | none at runtime |
| Rust | [`ami-router-client`](rust/README.md) on crates.io | `ureq`, `serde`, `serde_json` |

Each client's README covers installing, using and testing it. All of them are MIT licensed; the Python, TypeScript and Rust folders carry their own copy of the license, since each is published on its own. The Go module needs no copy: Go adds the repository's root license to a nested module's download.

## Publish

Bump the version in the package's manifest first. For Python, use `uv version <new version>`, which keeps `uv.lock` in step.

Then push a tag for the client, such as `router-clients/python/v0.2.0`, and that client's release workflow publishes it: [`release-python.yml`](../.github/workflows/release-python.yml), [`release-typescript.yml`](../.github/workflows/release-typescript.yml) or [`release-rust.yml`](../.github/workflows/release-rust.yml). Each runs only for its own client's tags. It checks the tag against the manifest's version and runs the tests first, and after publishing it creates the tag's GitHub Release. It uses each registry's trusted publishing, so no tokens are stored in GitHub:

```bash
git tag router-clients/python/v0.2.0 && git push origin router-clients/python/v0.2.0
```

Each registry has to trust the workflow first: set up trusted publishing for the client's workflow file, with owner `tbdsux` and repository `ami-sdk`. To publish by hand instead, run the client's command below from its folder, and don't push a tag for that version, or the workflow fails trying to publish it again:

```bash
cd router-clients/python && uv build --clear && uv publish
```

```bash
cd router-clients/typescript && npm publish
```

```bash
cd router-clients/rust && cargo publish
```

The Go client is released with a `router-clients/go/` tag, apart from the SDK. Its `go.mod` builds against the SDK in this repository through a `replace`, which users ignore: they get the SDK version it requires. When the client needs a newer SDK, require a released SDK version first. Any SDK version from v0.1.0 on works, since earlier commits also contain `amirouter` and Go would find it in both modules:

```bash
cd router-clients/go && go mod edit -require=github.com/tbdsux/ami-sdk@v0.2.0
```

An untagged SDK commit works too: `go list -m github.com/tbdsux/ami-sdk@<commit>`, run outside a module, prints its version. Commit and push the change, then tag:

```bash
git tag router-clients/go/v0.2.0 && git push origin router-clients/go/v0.2.0
```
