// Package ami defines provider-neutral interfaces for AI web search, scraping,
// answer and research APIs. Each provider lives in its own subpackage
// (ami-sdk/exa, ami-sdk/tavily, ...) and its Client implements one or more of
// Searcher, Scraper, Answerer and Researcher.
//
//	var s ami.Searcher = exa.New(ami.Config{APIKey: os.Getenv("EXA_API_KEY")})
//	res, err := s.Search(ctx, ami.SearchRequest{
//		Query:   "go generics",
//		Limit:   5,
//		Options: &exa.SearchOptions{Contents: &exa.Contents{Text: true}},
//	})
//
//	page, err := firecrawl.New(ami.Config{APIKey: key}).Scrape(ctx, ami.ScrapeRequest{URL: "https://go.dev"})
//
// Non-2xx responses return *APIError; a failed URL inside a 200 response returns a plain error.
package ami

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net/http"
)

// Searcher runs a web search.
type Searcher interface {
	Search(ctx context.Context, req SearchRequest) (*SearchResponse, error)
}

// Scraper fetches one URL and returns its content.
type Scraper interface {
	Scrape(ctx context.Context, req ScrapeRequest) (*Page, error)
}

// Answerer answers a question in one call, with the sources it cites.
type Answerer interface {
	Answer(ctx context.Context, req AnswerRequest) (*Answer, error)
}

// AnswerRequest is a provider-neutral question.
type AnswerRequest struct {
	Query string
	// Options holds provider-specific settings, e.g. *exa.AnswerOptions.
	Options any
}

// Answer is a generated answer and the sources it cites.
type Answer struct {
	// Content is the answer, usually markdown; JSON text when an output schema was requested.
	Content   string
	Citations []Citation
	Raw       json.RawMessage
}

// Researcher runs a deep-research task and returns a cited report. Most
// providers run these asynchronously; Research polls until the task finishes,
// which can take minutes, so give ctx a generous deadline.
type Researcher interface {
	Research(ctx context.Context, req ResearchRequest) (*Report, error)
}

// ResearchRequest is a provider-neutral research task.
type ResearchRequest struct {
	// Query is the research question or instructions.
	Query string
	// ResumeID waits on a task started earlier (the ID from a *PendingError)
	// instead of starting, and paying for, a new one. Query is ignored when set.
	ResumeID string
	// Options holds provider-specific settings, e.g. *exa.ResearchOptions.
	Options any
}

// Report is the result of a research task.
type Report struct {
	// ID is the provider's task ID; "" for synchronous providers.
	ID string
	// Content is the report, usually markdown; JSON text when an output schema was requested.
	Content   string
	Citations []Citation
	Raw       json.RawMessage
}

// Citation is a source the report cites.
type Citation struct {
	Title string
	URL   string
}

// Crawler crawls a site from a start URL and returns its pages. Most providers
// crawl asynchronously; Crawl polls until the job finishes.
type Crawler interface {
	Crawl(ctx context.Context, req CrawlRequest) (*CrawlResult, error)
}

// CrawlRequest is a provider-neutral crawl.
type CrawlRequest struct {
	URL string
	// Limit is the maximum number of pages; 0 uses the provider's default.
	Limit int
	// ResumeID waits on a crawl started earlier (the ID from a *PendingError). URL is ignored when set.
	ResumeID string
	// Options holds provider-specific settings, e.g. *firecrawl.CrawlOptions.
	Options any
}

// CrawlResult holds the crawled pages.
type CrawlResult struct {
	// ID is the provider's job ID; "" for synchronous providers.
	ID    string
	Pages []Page
	// Raw is the provider's last response body (the last page of results when paginated).
	Raw json.RawMessage
}

// Chunk is one piece of a streamed answer or report. Text is new text to
// append, and Citations arrive whenever the provider sends them, often at the
// end. A chunk with neither is a progress event; read Raw for its details.
type Chunk struct {
	Text      string
	Citations []Citation
	// ID is the task ID, when a research stream reports one. If the stream
	// drops, pass it to ResearchRequest.ResumeID to collect the report by polling.
	ID  string
	Raw json.RawMessage
}

// AnswerStreamer streams an answer as it's generated. Breaking out of the
// range loop closes the connection.
type AnswerStreamer interface {
	AnswerStream(ctx context.Context, req AnswerRequest) iter.Seq2[Chunk, error]
}

// ResearchStreamer streams a research report as it's written. Breaking out of
// the range loop closes the connection; the task may keep running at the provider.
type ResearchStreamer interface {
	ResearchStream(ctx context.Context, req ResearchRequest) iter.Seq2[Chunk, error]
}

// PendingError is returned when ctx ends before an async research task or
// crawl finishes. The job keeps running at the provider; pass ID as
// ResumeID to collect it later.
type PendingError struct {
	Provider string
	ID       string
	Err      error // the context's error
}

// Error names the provider and the task that's still running.
func (e *PendingError) Error() string {
	return fmt.Sprintf("%s: task %s still running: %v", e.Provider, e.ID, e.Err)
}

// Unwrap returns the context's error, so errors.Is(err, context.DeadlineExceeded) works.
func (e *PendingError) Unwrap() error { return e.Err }

// SearchRequest is a provider-neutral search query.
type SearchRequest struct {
	Query string
	// Limit is the maximum number of results; 0 uses the provider's default.
	// Providers without a result-count parameter truncate client-side.
	Limit int
	// Options holds provider-specific settings, e.g. *exa.SearchOptions.
	// A provider returns an error for any type other than its own. nil uses defaults.
	Options any
}

// SearchResponse holds normalized results plus the provider's original body.
type SearchResponse struct {
	Results []Result
	Raw     json.RawMessage
}

// Result is one search hit.
type Result struct {
	Title   string
	URL     string
	Snippet string
	// Content is the full page text, when the provider returned it.
	Content string
}

// ScrapeRequest asks for the content of one URL.
type ScrapeRequest struct {
	URL string
	// Options holds provider-specific settings, e.g. *firecrawl.ScrapeOptions.
	Options any
}

// Page is the scraped content of one URL.
type Page struct {
	URL   string
	Title string
	// Content is markdown when the provider supports it, otherwise plain text or HTML.
	Content string
	Raw     json.RawMessage
}

// Config configures a provider client. Pass it to the provider's New.
type Config struct {
	APIKey string
	// HTTPClient defaults to http.DefaultClient. Use its Transport for retries or rate limits.
	HTTPClient *http.Client
	// BaseURL replaces every host the provider uses (for tests and proxies).
	BaseURL string
}

// Base returns BaseURL if set, otherwise def.
func (c Config) Base(def string) string {
	if c.BaseURL != "" {
		return c.BaseURL
	}

	return def
}

// ErrRateLimited matches an *APIError with HTTP status 429 via errors.Is.
var ErrRateLimited = errors.New("ami: rate limited")

// APIError is returned for any non-2xx response.
type APIError struct {
	Provider   string
	StatusCode int
	Body       string
}

// Error shows the provider, the HTTP status and the first 300 bytes of the body.
func (e *APIError) Error() string {
	body := e.Body
	if len(body) > 300 {
		body = body[:300] + "..."
	}

	return fmt.Sprintf("%s: HTTP %d: %s", e.Provider, e.StatusCode, body)
}

// Is makes errors.Is(err, ErrRateLimited) true for HTTP 429.
func (e *APIError) Is(target error) bool {
	return target == ErrRateLimited && e.StatusCode == http.StatusTooManyRequests
}
