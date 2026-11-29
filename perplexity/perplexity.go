// Package perplexity is a client for the Perplexity Search API, which returns
// ranked results without a generated answer, and its Agent API for answers and research.
// Docs: https://docs.perplexity.ai/api-reference/search-post
package perplexity

import (
	"context"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "perplexity"
	defaultBase = "https://api.perplexity.ai"
)

// Client implements ami.Searcher, ami.Answerer and ami.Researcher.
type Client struct {
	hc   *httpx.Client
	base string
}

var _ ami.Searcher = (*Client)(nil)

// New returns a client authenticated with cfg.APIKey.
func New(cfg ami.Config) *Client {
	auth := httpx.H("Authorization", "Bearer "+cfg.APIKey)
	return &Client{hc: httpx.New(provider, cfg, auth), base: cfg.Base(defaultBase)}
}

// SearchOptions are optional /search fields. SearchRequest.Limit maxes out at 20.
type SearchOptions struct {
	SearchType           string   `json:"search_type,omitempty"` // web (default), fast, people
	Country              string   `json:"country,omitempty"`     // ISO 3166-1 alpha-2
	SearchLanguageFilter []string `json:"search_language_filter,omitempty"`
	// SearchDomainFilter limits results to these domains; prefix one with "-" to exclude it.
	SearchDomainFilter  []string `json:"search_domain_filter,omitempty"`
	SearchRecencyFilter string   `json:"search_recency_filter,omitempty"` // hour, day, week, month, year
	// Publication date filters, MM/DD/YYYY. Not combinable with SearchRecencyFilter.
	SearchAfterDateFilter  string `json:"search_after_date_filter,omitempty"`
	SearchBeforeDateFilter string `json:"search_before_date_filter,omitempty"`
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
			Title   string `json:"title"`
			URL     string `json:"url"`
			Snippet string `json:"snippet"`
		} `json:"results"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/search", nil, body, &out)
	if err != nil {
		return nil, err
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, r := range out.Results {
		res.Results = append(res.Results, ami.Result{Title: r.Title, URL: r.URL, Snippet: r.Snippet})
	}

	return res, nil
}
