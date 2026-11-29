// Package valyu is a client for Valyu's search, contents and DeepResearch APIs.
// Docs: https://docs.valyu.ai/api-reference/endpoint/search
package valyu

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "valyu"
	defaultBase = "https://api.valyu.ai"
)

// Client implements ami.Searcher, ami.Scraper and ami.Researcher.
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
	return &Client{hc: httpx.New(provider, cfg, httpx.H("X-API-Key", cfg.APIKey)), base: cfg.Base(defaultBase)}
}

// SearchOptions are optional /search fields. The API rejects unknown fields.
type SearchOptions struct {
	SearchType         string   `json:"search_type,omitempty"` // all, web, proprietary, news
	MaxPrice           float64  `json:"max_price,omitempty"`
	RelevanceThreshold float64  `json:"relevance_threshold,omitempty"`
	IncludedSources    []string `json:"included_sources,omitempty"`
	ExcludedSources    []string `json:"excluded_sources,omitempty"`
	ResponseLength     any      `json:"response_length,omitempty"` // short, medium, large, max, or a char count
	StartDate          string   `json:"start_date,omitempty"`
	EndDate            string   `json:"end_date,omitempty"`
	CountryCode        string   `json:"country_code,omitempty"`
	FastMode           bool     `json:"fast_mode,omitempty"`
}

// ScrapeOptions are optional /contents fields.
type ScrapeOptions struct {
	ResponseLength  any     `json:"response_length,omitempty"`
	MaxPriceDollars float64 `json:"max_price_dollars,omitempty"`
	ExtractEffort   string  `json:"extract_effort,omitempty"` // auto, normal, high
	MaxAge          *int    `json:"max_age,omitempty"`        // seconds, 0 forces a live crawl
	Summary         any     `json:"summary,omitempty"`        // bool, instruction string, or JSON schema
}

// Search implements ami.Searcher with POST /v1/search.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		Query         string `json:"query"`
		MaxNumResults int    `json:"max_num_results,omitempty"`
		*SearchOptions
	}{req.Query, req.Limit, o}

	var out struct {
		Success bool   `json:"success"`
		Error   string `json:"error"`
		Results []struct {
			Title       string          `json:"title"`
			URL         string          `json:"url"`
			Description string          `json:"description"`
			Content     json.RawMessage `json:"content"` // structured sources return an object
		} `json:"results"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/search", nil, body, &out)
	if err != nil {
		return nil, err
	}

	if !out.Success {
		return nil, fmt.Errorf("%s: %s", provider, cmp.Or(out.Error, "success=false"))
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, r := range out.Results {
		res.Results = append(res.Results, ami.Result{
			Title:   r.Title,
			URL:     r.URL,
			Snippet: r.Description,
			Content: httpx.Text(r.Content),
		})
	}

	return res, nil
}

// Scrape implements ami.Scraper with POST /v1/contents.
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
		Error   string `json:"error"`
		Results []struct {
			URL     string          `json:"url"`
			Status  string          `json:"status"` // success, failed, not_found
			Title   string          `json:"title"`
			Content json.RawMessage `json:"content"`
			Error   string          `json:"error"`
		} `json:"results"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/contents", nil, body, &out)
	if err != nil {
		return nil, err
	}

	if len(out.Results) == 0 {
		return nil, httpx.Failed(provider, req.URL, cmp.Or(out.Error, "no content returned"))
	}

	r := out.Results[0]
	if r.Status != "success" {
		return nil, httpx.Failed(provider, req.URL, cmp.Or(r.Error, r.Status))
	}

	return &ami.Page{URL: r.URL, Title: r.Title, Content: httpx.Text(r.Content), Raw: raw}, nil
}
