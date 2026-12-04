# amirouter

Go client for the [AMI Router](https://github.com/tbdsux/ami-sdk/tree/main/router#readme). The router puts one HTTP API in front of many web search, scrape and research providers: it tries them in the order you set, and falls back to the next one when a provider fails.

`amirouter.Client` implements every interface in the [`ami`](https://github.com/tbdsux/ami-sdk#readme) package, so the router can stand in for any provider in the SDK. No dependencies beyond the SDK itself.

## Install

```bash
go get github.com/tbdsux/ami-sdk/router-clients/go/amirouter
```

## Use

Create an API key in the router's dashboard, then:

```go
router := amirouter.New(ami.Config{APIKey: os.Getenv("AMI_KEY"), BaseURL: "http://127.0.0.1:8090"})

res, err := router.Search(ctx, ami.SearchRequest{Query: "go generics", Limit: 5})

// Skip the routing order, and include the provider's original response in Raw.
res, err = router.Search(ctx, ami.SearchRequest{
	Query:   "go generics",
	Options: &amirouter.Options{Provider: "exa", Raw: true},
})

for chunk, err := range router.AnswerStream(ctx, ami.AnswerRequest{Query: "what is htmx?"}) {
	if err != nil {
		return err
	}

	fmt.Print(chunk.Text)
}
```

| Method | Endpoint | Interface |
|---|---|---|
| `Search` | `POST /v1/search` | `ami.Searcher` |
| `Scrape` | `POST /v1/scrape` | `ami.Scraper` |
| `Crawl` | `POST /v1/crawl` | `ami.Crawler` |
| `Answer` | `POST /v1/answer` | `ami.Answerer` |
| `Research` | `POST /v1/research` | `ami.Researcher` |
| `AnswerStream` | `POST /v1/answer`, streamed | `ami.AnswerStreamer` |
| `ResearchStream` | `POST /v1/research`, streamed | `ami.ResearchStreamer` |
| `Providers` | `GET /v1/providers` | |

Pass `*amirouter.Options` as any request's `Options`. Each reply's `Raw` is the router's reply, which also names the provider that served the call and the `attempts` that failed first.

## Errors

- **`*ami.APIError`** means the router couldn't serve the request. Its `Body` is the router's reply, with `error` and the failed `attempts`.
- **`*ami.PendingError`** means a crawl or research job outlasted the router's long timeout. The job keeps running at the provider, so collect it later instead of paying for a new one:

  ```go
  report, err := router.Research(ctx, ami.ResearchRequest{Query: "state of WebAssembly"})
  var pending *ami.PendingError
  if errors.As(err, &pending) {
  	report, err = router.Research(ctx, ami.ResearchRequest{
  		ResumeID: pending.ID,
  		Options:  &amirouter.Options{Provider: pending.Provider},
  	})
  }
  ```

- **A stream that fails partway** yields an error after the chunks that arrived. One cut off before the router finishes it yields an error wrapping `io.ErrUnexpectedEOF`.

## Develop

The client is its own module, `github.com/tbdsux/ami-sdk/router-clients/go`, built against the SDK in this repository through the `replace` in its `go.mod`. The tests run against a fake router. From `router-clients/go`:

```bash
go test ./...
```

## License

[MIT](https://github.com/tbdsux/ami-sdk/blob/main/LICENSE), the same as the rest of the SDK.
