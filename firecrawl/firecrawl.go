// Package firecrawl is a client for Firecrawl's v2 search and scrape APIs.
// Docs: https://docs.firecrawl.dev/api-reference/endpoint/search
package firecrawl

import (
	"cmp"
	"context"
	"fmt"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "firecrawl"
	defaultBase = "https://api.firecrawl.dev"
)

// Client implements ami.Searcher and ami.Scraper.
type Client struct {
	hc   *httpx.Client
	base string
}

var (
	_ ami.Searcher = (*Client)(nil)
	_ ami.Scraper  = (*Client)(nil)
)

// New returns a client authenticated with cfg.APIKey.
func New(cfg ami.Config) *Client {
	auth := httpx.H("Authorization", "Bearer "+cfg.APIKey)
	return &Client{hc: httpx.New(provider, cfg, auth), base: cfg.Base(defaultBase)}
}

// SearchOptions are optional /search fields. Only web results are mapped into Results.
type SearchOptions struct {
	Categories     []string `json:"categories,omitempty"` // developer, gov, research, pdf
	IncludeDomains []string `json:"includeDomains,omitempty"`
	ExcludeDomains []string `json:"excludeDomains,omitempty"`
	TBS            string   `json:"tbs,omitempty"` // time filter, e.g. qdr:w
	Location       string   `json:"location,omitempty"`
	Country        string   `json:"country,omitempty"`
	Timeout        int      `json:"timeout,omitempty"` // ms
	// ScrapeOptions fills Result.Content, e.g. &ScrapeOptions{Formats: []any{"markdown"}}.
	ScrapeOptions *ScrapeOptions `json:"scrapeOptions,omitempty"`
}

// ScrapeOptions are optional /scrape fields.
type ScrapeOptions struct {
	// Formats takes "markdown" (default), "html", or objects like {"type":"json",...}.
	Formats         []any    `json:"formats,omitempty"`
	OnlyMainContent *bool    `json:"onlyMainContent,omitempty"`
	IncludeTags     []string `json:"includeTags,omitempty"`
	ExcludeTags     []string `json:"excludeTags,omitempty"`
	MaxAge          *int     `json:"maxAge,omitempty"`  // ms of cache tolerance
	WaitFor         int      `json:"waitFor,omitempty"` // ms
	Timeout         int      `json:"timeout,omitempty"` // ms
	Mobile          bool     `json:"mobile,omitempty"`
	Proxy           string   `json:"proxy,omitempty"` // basic, enhanced, auto
}

// Search implements ami.Searcher with POST /v2/search.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		Query string `json:"query"`
		Limit int    `json:"limit,omitempty"`
		*SearchOptions
	}{req.Query, req.Limit, o}

	var out struct {
		Data struct {
			Web []struct {
				URL         string `json:"url"`
				Title       string `json:"title"`
				Description string `json:"description"`
				Markdown    string `json:"markdown"`
			} `json:"web"`
		} `json:"data"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v2/search", nil, body, &out)
	if err != nil {
		return nil, err
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, r := range out.Data.Web {
		res.Results = append(res.Results, ami.Result{
			Title:   r.Title,
			URL:     r.URL,
			Snippet: r.Description,
			Content: r.Markdown,
		})
	}

	return res, nil
}

// Scrape implements ami.Scraper with POST /v2/scrape.
func (c *Client) Scrape(ctx context.Context, req ami.ScrapeRequest) (*ami.Page, error) {
	o, err := httpx.Opts[ScrapeOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		URL string `json:"url"`
		*ScrapeOptions
	}{req.URL, o}

	var out struct {
		Success bool   `json:"success"`
		Error   string `json:"error"`
		Data    struct {
			Markdown string `json:"markdown"`
			HTML     string `json:"html"`
			Metadata struct {
				Title      string `json:"title"`
				URL        string `json:"url"`
				SourceURL  string `json:"sourceURL"`
				StatusCode int    `json:"statusCode"`
			} `json:"metadata"`
		} `json:"data"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v2/scrape", nil, body, &out)
	if err != nil {
		return nil, err
	}

	if !out.Success {
		return nil, httpx.Failed(provider, req.URL, cmp.Or(out.Error, "success=false"))
	}

	m := out.Data.Metadata
	if m.StatusCode >= 400 {
		return nil, httpx.Failed(provider, req.URL, fmt.Sprintf("page returned HTTP %d", m.StatusCode))
	}

	return &ami.Page{
		URL:     cmp.Or(m.URL, m.SourceURL, req.URL),
		Title:   m.Title,
		Content: cmp.Or(out.Data.Markdown, out.Data.HTML),
		Raw:     raw,
	}, nil
}
