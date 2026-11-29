// Package parallel is a client for Parallel's search, extract, responses (answer) and task (research) APIs.
// Both endpoints reject unknown fields, so every option is omitempty.
// Docs: https://docs.parallel.ai/api-reference/search-api/search
package parallel

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "parallel"
	defaultBase = "https://api.parallel.ai"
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

// New returns a client authenticated with cfg.APIKey.
func New(cfg ami.Config) *Client {
	return &Client{hc: httpx.New(provider, cfg, httpx.H("x-api-key", cfg.APIKey)), base: cfg.Base(defaultBase)}
}

// SearchOptions are optional /v1/search fields. SearchRequest.Query is sent as the keyword query.
type SearchOptions struct {
	Objective        string          `json:"objective,omitempty"` // natural-language goal
	Mode             string          `json:"mode,omitempty"`      // turbo, fast, basic, advanced
	MaxCharsTotal    int             `json:"max_chars_total,omitempty"`
	AdvancedSettings *SearchSettings `json:"advanced_settings,omitempty"`
}

// SearchSettings is advanced_settings for search. SearchRequest.Limit overrides MaxResults.
type SearchSettings struct {
	MaxResults   int           `json:"max_results,omitempty"`
	SourcePolicy *SourcePolicy `json:"source_policy,omitempty"`
	FetchPolicy  *FetchPolicy  `json:"fetch_policy,omitempty"`
	Location     string        `json:"location,omitempty"`
}

// SourcePolicy limits which sources are used.
type SourcePolicy struct {
	IncludeDomains []string `json:"include_domains,omitempty"`
	ExcludeDomains []string `json:"exclude_domains,omitempty"`
	AfterDate      string   `json:"after_date,omitempty"` // YYYY-MM-DD
}

// FetchPolicy sets how fresh fetched pages must be and how long fetching may take.
type FetchPolicy struct {
	MaxAgeSeconds        int     `json:"max_age_seconds,omitempty"` // minimum 600
	TimeoutSeconds       float64 `json:"timeout_seconds,omitempty"`
	DisableCacheFallback bool    `json:"disable_cache_fallback,omitempty"`
}

// ScrapeOptions are optional /v1/extract fields.
type ScrapeOptions struct {
	Objective        string           `json:"objective,omitempty"`
	SearchQueries    []string         `json:"search_queries,omitempty"`
	MaxCharsTotal    int              `json:"max_chars_total,omitempty"`
	AdvancedSettings *ExtractSettings `json:"advanced_settings,omitempty"`
}

// ExtractSettings is advanced_settings for extract. FullContent defaults to true here.
type ExtractSettings struct {
	FullContent any          `json:"full_content,omitempty"` // true, false or {"max_chars_per_result": n}
	Links       bool         `json:"links,omitempty"`
	FetchPolicy *FetchPolicy `json:"fetch_policy,omitempty"`
}

// Search implements ami.Searcher with POST /v1/search.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		SearchQueries []string `json:"search_queries"`
		SearchOptions
	}{SearchQueries: []string{req.Query}}

	if o != nil {
		body.SearchOptions = *o
	}

	if req.Limit > 0 {
		var s SearchSettings
		if body.AdvancedSettings != nil {
			s = *body.AdvancedSettings
		}

		s.MaxResults = req.Limit
		body.AdvancedSettings = &s
	}

	var out struct {
		Results []struct {
			URL      string   `json:"url"`
			Title    string   `json:"title"`
			Excerpts []string `json:"excerpts"`
		} `json:"results"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/search", nil, body, &out)
	if err != nil {
		return nil, err
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, r := range out.Results {
		res.Results = append(res.Results, ami.Result{
			Title:   r.Title,
			URL:     r.URL,
			Snippet: strings.Join(r.Excerpts, "\n"),
		})
	}

	return res, nil
}

// Scrape implements ami.Scraper with POST /v1/extract.
func (c *Client) Scrape(ctx context.Context, req ami.ScrapeRequest) (*ami.Page, error) {
	o, err := httpx.Opts[ScrapeOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		URLs []string `json:"urls"`
		ScrapeOptions
	}{URLs: []string{req.URL}}

	if o != nil {
		body.ScrapeOptions = *o
	}

	var s ExtractSettings
	if body.AdvancedSettings != nil {
		s = *body.AdvancedSettings
	}

	if s.FullContent == nil {
		s.FullContent = true
	}

	body.AdvancedSettings = &s
	var out struct {
		Results []struct {
			URL         string   `json:"url"`
			Title       string   `json:"title"`
			Excerpts    []string `json:"excerpts"`
			FullContent string   `json:"full_content"`
		} `json:"results"`
		Errors []struct {
			ErrorType      string `json:"error_type"`
			HTTPStatusCode *int   `json:"http_status_code"`
		} `json:"errors"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/extract", nil, body, &out)
	if err != nil {
		return nil, err
	}

	if len(out.Results) == 0 {
		reason := "no content returned"
		if len(out.Errors) > 0 {
			e := out.Errors[0]
			reason = e.ErrorType
			if e.HTTPStatusCode != nil {
				reason = fmt.Sprintf("%s (HTTP %d)", e.ErrorType, *e.HTTPStatusCode)
			}
		}

		return nil, httpx.Failed(provider, req.URL, reason)
	}

	r := out.Results[0]
	content := cmp.Or(r.FullContent, strings.Join(r.Excerpts, "\n"))
	return &ami.Page{URL: r.URL, Title: r.Title, Content: content, Raw: raw}, nil
}
