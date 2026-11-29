// Package linkup is a client for Linkup's search, fetch and research APIs, plus answers via search.
// Docs: https://docs.linkup.so/pages/documentation/api-reference/endpoint/post-search
package linkup

import (
	"context"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "linkup"
	defaultBase = "https://api.linkup.so"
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
	auth := httpx.H("Authorization", "Bearer "+cfg.APIKey)
	return &Client{hc: httpx.New(provider, cfg, auth), base: cfg.Base(defaultBase)}
}

// SearchOptions are optional /search fields. outputType is always searchResults.
type SearchOptions struct {
	Depth          string   `json:"depth,omitempty"` // flash, fast, standard (default here), deep
	IncludeDomains []string `json:"includeDomains,omitempty"`
	ExcludeDomains []string `json:"excludeDomains,omitempty"`
	FromDate       string   `json:"fromDate,omitempty"` // YYYY-MM-DD
	ToDate         string   `json:"toDate,omitempty"`
}

// ScrapeOptions are optional /fetch fields.
type ScrapeOptions struct {
	RenderJS          bool   `json:"renderJs,omitempty"`
	IncludeRawContent bool   `json:"includeRawContent,omitempty"`
	ExtractImages     bool   `json:"extractImages,omitempty"`
	Mode              string `json:"mode,omitempty"` // standard or pro
}

// Search implements ami.Searcher with POST /v1/search.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		Q          string `json:"q"`
		OutputType string `json:"outputType"`
		MaxResults int    `json:"maxResults,omitempty"`
		SearchOptions
	}{Q: req.Query, OutputType: "searchResults", MaxResults: req.Limit}

	if o != nil {
		body.SearchOptions = *o
	}

	if body.Depth == "" {
		body.Depth = "standard"
	}

	var out struct {
		Results []struct {
			Type    string `json:"type"`
			Name    string `json:"name"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"results"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/search", nil, body, &out)
	if err != nil {
		return nil, err
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, r := range out.Results {
		if r.Type != "text" { // image results only have name and url
			continue
		}

		res.Results = append(res.Results, ami.Result{Title: r.Name, URL: r.URL, Snippet: r.Content})
	}

	return res, nil
}

// Scrape implements ami.Scraper with POST /v1/fetch.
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
		Markdown string `json:"markdown"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/fetch", nil, body, &out)
	if err != nil {
		return nil, err
	}

	return &ami.Page{URL: req.URL, Content: out.Markdown, Raw: raw}, nil
}
