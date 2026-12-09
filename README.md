# ami-sdk

A unified Go client for AI web search, scraping, crawling, answer and research APIs. It has one interface each for search, scrape, crawl, answers and research, plus streaming for answers and research. It covers 20 providers and uses only the standard library.

Exa · Tavily · Parallel · Linkup · TinyFish · Firecrawl · Valyu · You.com · Serper · Jina · Olostep · Spider · Browserbase · Brave · Perplexity · SerpApi · SearXNG · DeepSeek · Cloudflare Browser Rendering · Bright Data

## Install

```bash
go get github.com/tbdsux/ami-sdk
```

Requires Go 1.23+.

## API keys

Sign up with a provider, then create a key in its dashboard. The environment variable each provider's live tests read is listed under [Providers](#providers).

| Provider | Get a key | How to get one | API docs |
|---|---|---|---|
| [Exa](https://exa.ai) | [dashboard.exa.ai/api-keys](https://dashboard.exa.ai/api-keys) | [Quickstart](https://exa.ai/docs/get-started/quickstart) | [exa.ai/docs](https://exa.ai/docs) |
| [Tavily](https://www.tavily.com) | [app.tavily.com](https://app.tavily.com) | [Quickstart](https://docs.tavily.com/documentation/quickstart) | [docs.tavily.com](https://docs.tavily.com) |
| [Parallel](https://parallel.ai) | [platform.parallel.ai](https://platform.parallel.ai), under Settings | [FAQ](https://docs.parallel.ai/resources/faqs) | [docs.parallel.ai](https://docs.parallel.ai) |
| [Linkup](https://www.linkup.so) | [app.linkup.so](https://app.linkup.so) | [Authentication](https://docs.linkup.so/pages/documentation/platform/authentication) | [docs.linkup.so](https://docs.linkup.so) |
| [TinyFish](https://www.tinyfish.ai) | [agent.tinyfish.ai/api-keys](https://agent.tinyfish.ai/api-keys) | [Authentication](https://docs.tinyfish.ai/authentication) | [docs.tinyfish.ai](https://docs.tinyfish.ai) |
| [Firecrawl](https://www.firecrawl.dev) | [firecrawl.dev/app/api-keys](https://www.firecrawl.dev/app/api-keys) | [Authentication](https://docs.firecrawl.dev/api-reference/v2-introduction) | [docs.firecrawl.dev](https://docs.firecrawl.dev) |
| [Valyu](https://www.valyu.ai) | [platform.valyu.ai](https://platform.valyu.ai) | [Quickstart](https://docs.valyu.ai/quickstart) | [docs.valyu.ai](https://docs.valyu.ai/api-reference/overview) |
| [You.com](https://you.com) | [you.com/platform/api-keys](https://you.com/platform/api-keys) | [API keys](https://you.com/docs/administration/api-keys) | [you.com/docs](https://you.com/docs/) |
| [Serper](https://serper.dev) | [serper.dev/api-keys](https://serper.dev/api-keys) | none | [Playground](https://serper.dev/playground) |
| [Jina](https://jina.ai) | [jina.ai/api-dashboard](https://jina.ai/api-dashboard) | [Reader](https://jina.ai/reader/) | [docs.jina.ai](https://docs.jina.ai) |
| [Olostep](https://www.olostep.com) | [olostep.com/dashboard](https://www.olostep.com/dashboard/) | [Authentication](https://docs.olostep.com/get-started/authentication) | [docs.olostep.com](https://docs.olostep.com) |
| [Spider](https://spider.cloud) | [spider.cloud/api-keys](https://spider.cloud/api-keys/) | [Authentication](https://spider.cloud/docs/core/authentication/) | [spider.cloud/docs/api](https://spider.cloud/docs/api/) |
| [Browserbase](https://www.browserbase.com) | [browserbase.com/settings](https://www.browserbase.com/settings) | [Getting started](https://docs.browserbase.com/welcome/getting-started) | [docs.browserbase.com](https://docs.browserbase.com/reference/api/overview) |
| [Brave](https://brave.com/search/api/) | [api-dashboard.search.brave.com/app/keys](https://api-dashboard.search.brave.com/app/keys) | [Authentication](https://api-dashboard.search.brave.com/documentation/guides/authentication) | [Brave docs](https://api-dashboard.search.brave.com/documentation) |
| [Perplexity](https://www.perplexity.ai/api-platform) | [console.perplexity.ai/project/keys](https://console.perplexity.ai/project/keys) | [API key management](https://docs.perplexity.ai/docs/admin/api-key-management) | [docs.perplexity.ai](https://docs.perplexity.ai) |
| [SerpApi](https://serpapi.com) | [serpapi.com/manage-api-key](https://serpapi.com/manage-api-key) | [Getting started](https://serpapi.com/blog/getting-started-with-serpapi-the-web-search-api/) | [serpapi.com/search-api](https://serpapi.com/search-api) |
| [SearXNG](https://github.com/searxng/searxng) | no key, self-hosted | [Installation](https://docs.searxng.org/admin/installation.html) | [Search API](https://docs.searxng.org/dev/search_api.html) |
| [DeepSeek](https://www.deepseek.com) | [platform.deepseek.com/api_keys](https://platform.deepseek.com/api_keys) | [Your first API call](https://api-docs.deepseek.com) | [Search & Fetch](https://api-docs.deepseek.com/guides/search/) |
| [Cloudflare](https://www.cloudflare.com/products/browser-run/) | [dash.cloudflare.com/profile/api-tokens](https://dash.cloudflare.com/profile/api-tokens) | [Get started](https://developers.cloudflare.com/browser-run/get-started/), [find your account ID](https://developers.cloudflare.com/fundamentals/account/find-account-and-zone-ids/) | [API reference](https://developers.cloudflare.com/api/resources/browser_rendering/) |
| [Bright Data](https://brightdata.com) | [brightdata.com/cp/setting/users](https://brightdata.com/cp/setting/users) | [Authentication](https://docs.brightdata.com/api-reference/authentication) | [docs.brightdata.com](https://docs.brightdata.com) |

A few providers need more than a key:

- **Brave:** subscribe to a plan before you create a key. Search needs the Search plan; `Answer`, `AnswerStream` and the research calls need the Answers plan.
- **Perplexity:** the key works only once the project has API credits.
- **Serper:** has no public docs; the playground shows each request.
- **SearXNG:** add `json` to [`search.formats`](https://docs.searxng.org/admin/settings/settings_search.html) in your instance's `settings.yml`, or JSON requests return 403.
- **Cloudflare:** create a token with the Browser Rendering - Edit permission (newer docs call it Browser Run - Edit), and copy your account ID.
- **Bright Data:** also create a [SERP API zone](https://docs.brightdata.com/products/serp-api/quickstart) for search and a [Web Unlocker zone](https://docs.brightdata.com/products/web-unlocker/quickstart) for scrape, and pass their names as `SerpZone` and `UnlockerZone`. Only account admins can create keys.

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/tavily"
)

func main() {
	ctx := context.Background()
	c := tavily.New(ami.Config{APIKey: os.Getenv("TAVILY_API_KEY")})

	res, err := c.Search(ctx, ami.SearchRequest{Query: "go generics", Limit: 5})
	if err != nil {
		log.Fatal(err)
	}
	for _, r := range res.Results {
		fmt.Println(r.Title, r.URL)
		fmt.Println("   ", r.Snippet)
	}

	page, err := c.Scrape(ctx, ami.ScrapeRequest{URL: "https://go.dev/doc/"})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(page.Title, len(page.Content), "chars")
}
```

Each provider is its own package with a `New` constructor, usually `New(ami.Config{APIKey: key})`. Cloudflare, Bright Data and SearXNG take different fields; the [Providers](#providers) table lists them. Most clients implement both search and scrape. Brave, Perplexity, SerpApi and SearXNG have no scrape, and Cloudflare has no search. Some providers also implement crawl, answers, research and streaming; the [Crawl](#crawl), [Answers](#answers), [Research](#research) and [Streaming](#streaming) sections list them:

```go
type Searcher interface {
	Search(ctx context.Context, req SearchRequest) (*SearchResponse, error)
}

type Scraper interface {
	Scrape(ctx context.Context, req ScrapeRequest) (*Page, error)
}

type Crawler interface {
	Crawl(ctx context.Context, req CrawlRequest) (*CrawlResult, error)
}

type Answerer interface {
	Answer(ctx context.Context, req AnswerRequest) (*Answer, error)
}

type Researcher interface {
	Research(ctx context.Context, req ResearchRequest) (*Report, error)
}

type AnswerStreamer interface {
	AnswerStream(ctx context.Context, req AnswerRequest) iter.Seq2[Chunk, error]
}

type ResearchStreamer interface {
	ResearchStream(ctx context.Context, req ResearchRequest) iter.Seq2[Chunk, error]
}
```

The three constructors with different fields:

```go
sx := searxng.New(ami.Config{BaseURL: "http://localhost:8080"}) // your instance, no key
cf := cloudflare.New(cloudflare.Config{AccountID: accountID, APIToken: apiToken}) // scrape only
bd := brightdata.New(brightdata.Config{
	APIKey:       apiKey,
	SerpZone:     "my_serp_zone",
	UnlockerZone: "my_unlocker_zone", // leave empty a zone you don't use
})
```

## Swapping providers

Write your code against the interfaces, then pass in whichever provider you like:

```go
func topLinks(ctx context.Context, s ami.Searcher, q string) ([]string, error) {
	res, err := s.Search(ctx, ami.SearchRequest{Query: q, Limit: 5})
	if err != nil {
		return nil, err
	}
	var urls []string
	for _, r := range res.Results {
		urls = append(urls, r.URL)
	}
	return urls, nil
}

links, err := topLinks(ctx, exa.New(ami.Config{APIKey: exaKey}), "rust vs go")
links, err = topLinks(ctx, serper.New(ami.Config{APIKey: serperKey}), "rust vs go")
```

The library has no built-in fallback. Because every client shares the interfaces, writing your own takes a few lines:

```go
func searchAny(ctx context.Context, req ami.SearchRequest, providers ...ami.Searcher) (*ami.SearchResponse, error) {
	var errs []error
	for _, p := range providers {
		res, err := p.Search(ctx, req)
		if err == nil {
			return res, nil
		}
		errs = append(errs, err)
	}
	return nil, errors.Join(errs...)
}

res, err := searchAny(ctx, ami.SearchRequest{Query: "go 1.24 release notes"},
	exa.New(ami.Config{APIKey: exaKey}),
	tavily.New(ami.Config{APIKey: tavilyKey}),
	firecrawl.New(ami.Config{APIKey: firecrawlKey}))
```

## Provider-specific options

`Options` takes the provider's own `SearchOptions` or `ScrapeOptions` type, as a pointer or a value. If you pass another provider's type, the call returns an error and makes no request.

```go
res, err := exa.New(ami.Config{APIKey: key}).Search(ctx, ami.SearchRequest{
	Query: "llm evaluation",
	Limit: 10,
	Options: &exa.SearchOptions{
		Category:       "research paper",
		IncludeDomains: []string{"arxiv.org"},
		Contents:       &exa.Contents{Text: true, Highlights: true},
	},
})
```

```go
page, err := firecrawl.New(ami.Config{APIKey: key}).Scrape(ctx, ami.ScrapeRequest{
	URL: "https://example.com/pricing",
	Options: &firecrawl.ScrapeOptions{
		Formats: []any{"markdown"},
		WaitFor: 2000, // ms, for JS-rendered pages
	},
})
```

Jina's options become `X-` request headers, and the same `jina.Options` type works for both calls:

```go
page, err := jina.New(ami.Config{APIKey: key}).Scrape(ctx, ami.ScrapeRequest{
	URL:     "https://example.com",
	Options: &jina.Options{Engine: "browser", TargetSelector: "main", NoCache: true},
})
```

## Crawl

Crawl endpoints start at a URL, follow its links, and return each page's content as an `ami.Page`, the same type `Scrape` returns:

```go
res, err := firecrawl.New(ami.Config{APIKey: key}).Crawl(ctx, ami.CrawlRequest{
	URL:   "https://go.dev/doc/",
	Limit: 20,
	Options: &firecrawl.CrawlOptions{IncludePaths: []string{"^/doc/.*"}},
})
if err != nil {
	log.Fatal(err)
}
for _, p := range res.Pages {
	fmt.Println(p.URL, len(p.Content))
}
```

- **Page limit:** `Limit: 0` means 50 pages for every provider. Provider defaults run from 10 pages to unlimited, so the library picks one safe value instead.
- **Background crawls:** most providers crawl as a background job. `Crawl` polls it the same way `Research` does: temporary errors are retried, and a timeout returns an `*ami.PendingError` whose ID you pass back as `ResumeID`.
- **Failed pages:** pages that failed, or returned HTTP 400 or above, are left out of `Pages`.

| Package | How it crawls | Path patterns | Notes |
|---|---|---|---|
| `firecrawl` | background job | regex (`IncludePaths`) | The start URL must match `IncludePaths`, or nothing is crawled. Results are kept for 24 hours. |
| `olostep` | background job | globs (`IncludeURLs`, e.g. `/blog/**`) | Each page's content is fetched separately, one at a time. Pages over 6 MB come back empty. |
| `cloudflare` | background job | wildcards (`Scope.IncludePatterns`) | Uses the newer `/browser-run/` path. Results are kept for 14 days. |
| `tavily` | one call, up to 150 s | regex (`SelectPaths`) | No page titles. |
| `spider` | one call, capped at 2 minutes by default | regex (`Whitelist`) | No page titles. |

## Answers

Answer endpoints take a question and return a short generated answer with the sources it cites, in one call:

```go
ans, err := exa.New(ami.Config{APIKey: key}).Answer(ctx, ami.AnswerRequest{Query: "Who created the Go programming language?"})
if err != nil {
	log.Fatal(err)
}
fmt.Println(ans.Content)
for _, c := range ans.Citations {
	fmt.Println("-", c.Title, c.URL)
}
```

When you pass an output schema through `Options`, `Answer.Content` is the resulting JSON as text.

| Package | Answer API | Default when `Options` is nil | Notes |
|---|---|---|---|
| `exa` | `/answer` | `model: exa` | Set `Text: true` to get each citation's full page text in `Raw`. |
| `tavily` | `/search` with `include_answer` | `include_answer: basic` | Tavily has no separate answer endpoint. Every search result becomes a citation, not only the ones the answer used. |
| `linkup` | `/v1/search`, `outputType: sourcedAnswer` | `depth: standard` | Set `StructuredOutputSchema` (a JSON schema as a string) for JSON output. |
| `olostep` | `/v1/answers` | none | Takes about 3–30 s. Citations are URLs only. `JSONFormat` takes an object skeleton such as `{"author": ""}`. |
| `perplexity` | Agent API | `effort: fast` | Replaces the retired Sonar models. |
| `youcom` | `/v1/answer` | none | Queries are limited to 400 characters. No structured output. |
| `parallel` | Responses API | `reasoning.effort: medium`, about 15–20 s | Web search is always on. `Effort: "low"` takes about 5–10 s. |
| `brave` | AI Grounding (`model: brave`) | citations on | `Answer` collects a stream, because Brave only sends citations when streaming. Citations have URLs but no titles. Needs Brave's Answers plan. |
| `deepseek` | Chat Completions with the `deepseek_web_search` tool (`model: deepseek-flash`) | thinking off | `Thinking: true` runs deep thinking search, with up to about 20 searches and page reads. `Answer` collects a stream; `Raw` is the last event, whose `server_tool_calls` list every search. Billed by tokens only. |

Not covered:
- **Valyu:** its Answer API is deprecated, ends on December 17, 2026, and only streams. For a quick cited answer, use `valyu.Research` with `Mode: "instant"`, which usually takes under 30 seconds.

## Research

Research endpoints take a question and return a long report with citations. Most run as background jobs that take minutes, so `Research` starts the job and polls until it's done. Give `ctx` a generous deadline:

```go
r := parallel.New(ami.Config{APIKey: key})
ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
defer cancel()

rep, err := r.Research(ctx, ami.ResearchRequest{
	Query:   "Compare the EU and US approaches to AI regulation in 2026",
	Options: &parallel.ResearchOptions{Processor: "pro"},
})
var pending *ami.PendingError
if errors.As(err, &pending) {
	// Still running at the provider: collect the same job later instead of paying for a new one.
	rep, err = r.Research(context.Background(), ami.ResearchRequest{ResumeID: pending.ID})
}
if err != nil {
	log.Fatal(err)
}
fmt.Println(rep.Content)
for _, c := range rep.Citations {
	fmt.Println("-", c.Title, c.URL)
}
```

- **Polling:** every 5 seconds. Network errors, 429 and 5xx while polling are retried, since the job keeps running at the provider.
- **Running out of time:** if `ctx` ends before the job finishes, you get an `*ami.PendingError`. It wraps the context error, and its `ID` is the job's ID. Pass that ID as `ResumeID` to keep waiting on the same job.
- **Failed jobs:** if the provider reports the job failed or was cancelled, you get a plain error with the provider's reason, not a `PendingError`.
- **Structured output:** when you pass an output schema through `Options`, `Report.Content` is the resulting JSON as text.

| Package | Research API | Default when `Options` is nil | Notes |
|---|---|---|---|
| `exa` | Agent API (`/agent/runs`) | `effort: auto`, metered and capped at $5 | Exa removed its older Research API. Use `Effort: "minimal"` to `"xhigh"` for a fixed price per run. |
| `tavily` | `/research` | `model: auto` | Failed jobs come back without a reason. |
| `parallel` | Task API | `processor: pro`, a markdown report | `pro` usually takes 2–10 minutes, and the ultra tiers can take up to 2 hours. |
| `valyu` | DeepResearch | `mode: standard` | `max` mode can take up to 90 minutes. |
| `linkup` | `/v1/research` (beta) | `mode: auto`, `reasoningDepth: L` | For JSON output, set `StructuredOutputSchema` (a JSON schema as a string). |
| `perplexity` | Agent API, background mode | `effort: high` | Replaces the retired `sonar-deep-research` model. Any `<think>` blocks are stripped from the report. |
| `youcom` | `/v1/research`, background mode | `research_effort: standard` | Runs on `api.you.com`, a different host from search. |
| `tinyfish` | TinyResearch | `mode: deep`, $2 per run | Research must be enabled on your TinyFish account. Citations are URLs only, without titles. |
| `brave` | AI Grounding, research mode | up to 4 iterations, 180 s | Runs as one stream (no job ID, so it can't be resumed). Research mode returns no citations. |
| `jina` | DeepSearch | `reasoning_effort: medium` | Runs as one stream (no job ID). Its `<think>` reasoning is removed from the report. |

Not covered:
- **Firecrawl:** its deep-research endpoint is deprecated and goes away on December 10, 2026.
- **Olostep:** its `/v1/answers` endpoint gives short answers, not reports.

## Streaming

`AnswerStream` and `ResearchStream` return a Go iterator of chunks, so you print text as it arrives:

```go
for chunk, err := range exa.New(ami.Config{APIKey: key}).AnswerStream(ctx, ami.AnswerRequest{Query: "Who created Go?"}) {
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(chunk.Text)
	for _, c := range chunk.Citations {
		fmt.Println("\nsource:", c.URL)
	}
}
```

- **Chunk contents:** `Text` is new text to append, and `Citations` arrive whenever the provider sends them, often only at the end. A chunk with neither is a progress event, such as a search running; read its `Raw` for the details.
- **Stopping early:** breaking out of the loop closes the connection.
- **Dropped research streams:** chunks carry the job's `ID` when the provider reports one. If the stream drops, pass that ID to `Research` as `ResumeID` to collect the report by polling.

| Package | `AnswerStream` | `ResearchStream` | Notes |
|---|---|---|---|
| `exa` | ✓ | ✓ | Research: progress events stream, but the whole report arrives in the final chunk. |
| `perplexity` | ✓ | ✓ | Research streams in background mode, so a dropped stream can be resumed with `Research`. |
| `parallel` | ✓ | | Parallel currently sends the whole answer as one chunk, then one chunk per citation. |
| `deepseek` | ✓ | | Search progress arrives as progress chunks; citations arrive once, in the last chunk. |
| `brave` | ✓ | ✓ | Brave's inline `<citation>` and progress tags are removed from the text, even when a tag is split across chunks. |
| `tavily` | | ✓ | Text streams as it's written. There's no task ID, so a dropped stream can't be resumed. |
| `youcom` | | ✓ | You.com streams status only; the report is fetched when the task completes. |
| `tinyfish` | | ✓ | Only the final report is sent as text, because TinyFish's drafts can be revised mid-run. `ResumeID` re-attaches to a run's events (kept for an hour). |
| `jina` | | ✓ | `<think>` reasoning is removed from the text. |

## Raw responses

Every `SearchResponse` and `Page` has a `Raw` field holding the provider's original JSON. Use it to read fields the library doesn't map:

```go
res, err := exa.New(ami.Config{APIKey: key}).Search(ctx, ami.SearchRequest{Query: "go"})
if err != nil {
	log.Fatal(err)
}
var meta struct {
	CostDollars struct {
		Total float64 `json:"total"`
	} `json:"costDollars"`
}
if err := json.Unmarshal(res.Raw, &meta); err == nil {
	fmt.Printf("cost: $%.4f\n", meta.CostDollars.Total)
}
```

## Errors

```go
res, err := c.Search(ctx, req)
var apiErr *ami.APIError
switch {
case errors.Is(err, ami.ErrRateLimited):
	// HTTP 429: back off and retry
case errors.As(err, &apiErr):
	log.Printf("%s returned HTTP %d: %s", apiErr.Provider, apiErr.StatusCode, apiErr.Body)
case err != nil:
	// network or decode error, bad Options type, or a URL that failed inside a 200 response
default:
	_ = res
}
```

Any non-2xx response comes back as an `*ami.APIError`. When a scrape returns 200 but the provider reports that the URL itself failed, you get a plain error that includes the provider's reason.

## Configuration

```go
c := exa.New(ami.Config{
	APIKey:     key,
	HTTPClient: &http.Client{Timeout: 60 * time.Second},
	BaseURL:    "https://my-proxy.internal",
})
```

- **Timeouts.** Set a deadline on `ctx` or on the `http.Client`. A nil `HTTPClient` means `http.DefaultClient`, which has no timeout.
- **Retries and rate limiting.** The library doesn't retry. Wrap `http.Client.Transport` to add them.
- **`BaseURL`** replaces only the host, so paths keep their `/v1` or `/v2` prefix. Jina, Serper and TinyFish each use two hosts, and the override replaces both. It's mainly useful for proxies and `httptest` servers.
- **SerpApi's key goes in the URL,** because SerpApi has no header auth. The library strips query strings from network errors so the key doesn't end up in your logs. If you add a custom transport, make sure it doesn't log request URLs.

## Providers

| Package       | Live-test key                                                            | Full page text in search (`Result.Content`)                           | Notes                                                                                                                                                                                                                  |
| ------------- | ------------------------------------------------------------------------ | --------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `exa`         | `EXA_API_KEY`                                                            | `Contents: &exa.Contents{Text: true}`                                 | Snippet comes from highlights or a summary; you must request them. Scrape requests `text` by default.                                                                                                                  |
| `tavily`      | `TAVILY_API_KEY`                                                         | `IncludeRawContent: true`                                             |                                                                                                                                                                                                                        |
| `parallel`    | `PARALLEL_API_KEY`                                                       | not available                                                         | Excerpts go into Snippet. Scrape requests `full_content` by default.                                                                                                                                                   |
| `linkup`      | `LINKUP_API_KEY`                                                         | not available                                                         | Page text goes into Snippet. Search uses `depth: standard` unless you set Depth.                                                                                                                                       |
| `olostep`     | `OLOSTEP_API_KEY`                                                        | `ScrapeOptions: &olostep.SearchScrape{Formats: []string{"markdown"}}` | Scrape returns markdown by default.                                                                                                                                                                                    |
| `tinyfish`    | `TINYFISH_API_KEY`                                                       | not available                                                         | The API has no result count, so `Limit` trims results after they arrive.                                                                                                                                               |
| `browserbase` | `BROWSERBASE_API_KEY`                                                    | not available                                                         | Snippet needs `Excerpts: true`. Scrape returns markdown and follows redirects by default.                                                                                                                              |
| `firecrawl`   | `FIRECRAWL_API_KEY`                                                      | `ScrapeOptions: &firecrawl.ScrapeOptions{Formats: []any{"markdown"}}` | Only `web` results are mapped.                                                                                                                                                                                         |
| `valyu`       | `VALYU_API_KEY`                                                          | always included                                                       |                                                                                                                                                                                                                        |
| `youcom`      | `YDC_API_KEY`                                                            | `Extraction: &youcom.Extraction{ExtractionMode: "full_page"}`         |                                                                                                                                                                                                                        |
| `serper`      | `SERPER_API_KEY`                                                         | not available                                                         | Google results. Scrape requests markdown by default.                                                                                                                                                                   |
| `jina`        | `JINA_API_KEY`                                                           | included by default                                                   | Scrape works without a key, at a lower rate limit. `Limit` trims results after they arrive.                                                                                                                            |
| `spider`      | `SPIDER_API_KEY`                                                         | `FetchPageContent: true, ReturnFormat: "markdown"`                    | Scrape returns markdown by default.                                                                                                                                                                                    |
| `brave`       | `BRAVE_API_KEY`                                                          | not available                                                         | Search only. `Limit` is capped at 20. Put domain filters in the query (`site:go.dev`). `ExtraSnippets: true` adds up to 5 more excerpts to Snippet.                                                                    |
| `perplexity`  | `PERPLEXITY_API_KEY`                                                     | not available                                                         | Search only. Returns ranked results, not a generated answer. `Limit` is capped at 20.                                                                                                                                  |
| `serpapi`     | `SERPAPI_API_KEY`                                                        | not available                                                         | Search only. Google by default; set `Engine` for Bing, DuckDuckGo or Baidu. Google gives about 10 results per page, and `Limit` trims them.                                                                            |
| `searxng`     | `SEARXNG_URL`                                                            | not available                                                         | Search only. `New(ami.Config{BaseURL: url})` points at your instance and takes no key. Your instance must list `json` under `search.formats` in `settings.yml`. `Limit` trims results.                                                  |
| `deepseek`    | `DEEPSEEK_API_KEY`                                                       | `NeedContent: true`                                                   | `Limit` maxes out at 50. Put operators like `site:` and `after:2025` in the query.                                                                                                                                                      |
| `cloudflare`  | `CLOUDFLARE_ACCOUNT_ID`, `CLOUDFLARE_API_TOKEN`                          | n/a (scrape only)                                                     | `New(cloudflare.Config{AccountID: id, APIToken: token})`. The token needs the Browser Rendering - Edit permission. The markdown may start with YAML frontmatter.                                                                                     |
| `brightdata`  | `BRIGHTDATA_API_KEY`, `BRIGHTDATA_SERP_ZONE`, `BRIGHTDATA_UNLOCKER_ZONE` | not available                                                         | `New(brightdata.Config{APIKey: key, SerpZone: …, UnlockerZone: …})`. Search uses Google through the SERP zone, and `Limit` trims results. Scrape returns markdown through Web Unlocker. A scrape can take about 150 s, so give `ctx` at least 160 s. |

`Page.Content` is markdown when the provider supports it, otherwise plain text or HTML. For Firecrawl, Browserbase, Spider, Cloudflare and Bright Data, a scraped page whose own HTTP status is 400 or above returns an error instead of a page.

## Testing

```bash
go test ./...
```

These tests use local `httptest` servers and saved sample responses, so they need no network. For each provider, they check the request path, the auth header and how `Limit` is sent, and how the response maps onto the shared types.

The same run also checks the code style rules in [AGENTS.md](AGENTS.md), through a lint test in `internal/lint`. To insert any missing blank lines automatically:

```bash
go test ./internal/lint -fix
```

Live tests call the real APIs and spend credits, so they skip unless `AMI_LIVE=1` is set, even when API keys are in your environment. They run one search, one scrape and one answer for each provider that supports them. A provider is skipped unless every variable it needs is set. Cloudflare needs two and Bright Data needs three; the table above lists them:

```bash
AMI_LIVE=1 EXA_API_KEY=... TAVILY_API_KEY=... go test -run Live -v .
```

Answer streams run along with the answers.

Research runs cost more and take minutes, so they also need `AMI_LIVE_RESEARCH`. They use each provider's cheapest tier, but TinyFish has no tier below $2 per run:
- `AMI_LIVE_RESEARCH=1` runs `Research`.
- `AMI_LIVE_RESEARCH=stream` runs `ResearchStream` instead, for providers that offer it, so each run is paid for once.

```bash
AMI_LIVE=1 AMI_LIVE_RESEARCH=1 PARALLEL_API_KEY=... go test -run Live -v -timeout 40m .
```

Crawls need `AMI_LIVE_CRAWL=1` and fetch at most 3 pages of `https://go.dev/doc/`:

```bash
AMI_LIVE=1 AMI_LIVE_CRAWL=1 FIRECRAWL_API_KEY=... go test -run Live -v -timeout 20m .
```

## Status

Field names come from each provider's docs as of November 2026, but most providers haven't been tested against their live API yet. The least certain parts are:

- **Serper:** the scrape request and response fields.
- **Jina:** the shape of the search response.
- **Exa, Linkup, Olostep, TinyFish (fetch), Browserbase and Firecrawl:** the response shapes. Their docs had no real sample, so these were built from each API's schema.
- **Bright Data:** whether parsed Google results come back bare or wrapped in a `body` string. The library accepts both. Also unconfirmed: exactly what a markdown scrape returns.
- **SearXNG:** the response shape, which the docs don't document. The `engines` parameter is also undocumented.
- **Cloudflare:** the product was renamed "Browser Run", and the docs now show both a `/browser-rendering/` and a `/browser-run/` path. The library uses the older `/browser-rendering/`.
- **Olostep answers:** the docs disagree on whether a plain-text answer is the `result` field itself or a field inside it. The library accepts both.
- **Perplexity and Parallel answers:** with an output schema, the JSON is assumed to arrive as text in the answer message. Neither provider's docs show an example.
- **Research, every provider:** the response shapes for finished jobs. Most docs show only illustrative examples. Some specifics:
  - **Perplexity:** the docs show two polling paths, `/v1/agent/{id}` and `/v1/responses/{id}`. The library uses `/v1/agent/{id}`.
  - **You.com:** the polling response comes from its OpenAPI spec rather than an example.
  - **Linkup:** the endpoint is still in beta.
- **Streams, every provider:** the docs show few raw events. Each parser follows the documented event names and fields, but none has been checked against a live stream yet. The least documented are Perplexity's reasoning events, Brave's research-mode tags and Jina's final chunk.
- **Crawl:** Olostep's `failed` status and Cloudflare's error responses aren't fully documented.

If a live test fails, it prints part of the raw response, which shows which field name needs fixing.

Not included: map endpoints (URL lists only), batch jobs, retries outside polling, and a built-in fallback router.

## License

[MIT](LICENSE)
