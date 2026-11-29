// Package tavily is a client for Tavily's search, extract and research APIs, plus answers via search.
// Docs: https://docs.tavily.com/documentation/api-reference/endpoint/search
package tavily

import (
	"context"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "tavily"
	defaultBase = "https://api.tavily.com"
)

// Client implements ami.Searcher, ami.Scraper, ami.Answerer and ami.Researcher.
type Client struct {
	hc   *httpx.Client
	base string
}

var (
	_ ami.Searcher = (*Client)(nil)
	_ ami.Scraper  = (*Client)(nil)
)

// New returns a client authenticated with cfg.APIKey (tvly-...).
func New(cfg ami.Config) *Client {
	auth := httpx.H("Authorization", "Bearer "+cfg.APIKey)
	return &Client{hc: httpx.New(provider, cfg, auth), base: cfg.Base(defaultBase)}
}

// SearchOptions are optional /search fields.
type SearchOptions struct {
	SearchDepth    string   `json:"search_depth,omitempty"` // basic, advanced, fast, ultra-fast
	Topic          string   `json:"topic,omitempty"`        // general, news, finance
	TimeRange      string   `json:"time_range,omitempty"`   // day, week, month, year
	StartDate      string   `json:"start_date,omitempty"`   // YYYY-MM-DD
	EndDate        string   `json:"end_date,omitempty"`
	IncludeDomains []string `json:"include_domains,omitempty"`
	ExcludeDomains []string `json:"exclude_domains,omitempty"`
	Country        string   `json:"country,omitempty"`
	// IncludeRawContent fills Result.Content: true, "markdown" or "text".
	IncludeRawContent any `json:"include_raw_content,omitempty"`
}

// ScrapeOptions are optional /extract fields.
type ScrapeOptions struct {
	Format       string  `json:"format,omitempty"`        // markdown (default) or text
	ExtractDepth string  `json:"extract_depth,omitempty"` // basic or advanced
	Query        string  `json:"query,omitempty"`         // reranks content chunks
	Timeout      float64 `json:"timeout,omitempty"`       // seconds
}

// Search implements ami.Searcher with POST /search.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		Query      string `json:"query"`
		MaxResults int    `json:"max_results,omitempty"`
		*SearchOptions
	}{req.Query, req.Limit, o}

	var out struct {
		Results []struct {
			Title      string `json:"title"`
			URL        string `json:"url"`
			Content    string `json:"content"`
			RawContent string `json:"raw_content"`
		} `json:"results"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/search", nil, body, &out)
	if err != nil {
		return nil, err
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, r := range out.Results {
		res.Results = append(res.Results, ami.Result{
			Title:   r.Title,
			URL:     r.URL,
			Snippet: r.Content,
			Content: r.RawContent,
		})
	}

	return res, nil
}

// Scrape implements ami.Scraper with POST /extract.
func (c *Client) Scrape(ctx context.Context, req ami.ScrapeRequest) (*ami.Page, error) {
	o, err := httpx.Opts[ScrapeOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		URLs []string `json:"urls"`
		*ScrapeOptions
	}{[]string{req.URL}, o}

	var out struct {
		Results []struct {
			URL        string `json:"url"`
			RawContent string `json:"raw_content"`
		} `json:"results"`
		FailedResults []struct {
			Error string `json:"error"`
		} `json:"failed_results"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/extract", nil, body, &out)
	if err != nil {
		return nil, err
	}

	if len(out.Results) == 0 {
		reason := "no content returned"
		if len(out.FailedResults) > 0 {
			reason = out.FailedResults[0].Error
		}

		return nil, httpx.Failed(provider, req.URL, reason)
	}

	r := out.Results[0]
	return &ami.Page{URL: r.URL, Content: r.RawContent, Raw: raw}, nil
}
