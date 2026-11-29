// Package spider is a client for Spider's search and scrape APIs.
// Docs: https://spider.cloud/docs/api
package spider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "spider"
	defaultBase = "https://api.spider.cloud"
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

// SearchOptions are optional /search fields.
type SearchOptions struct {
	// FetchPageContent scrapes each result into Result.Content; set ReturnFormat to "markdown" with it.
	FetchPageContent bool   `json:"fetch_page_content,omitempty"`
	ReturnFormat     string `json:"return_format,omitempty"`
	Page             int    `json:"page,omitempty"`
	Country          string `json:"country,omitempty"`
	Language         string `json:"language,omitempty"`
	Location         string `json:"location,omitempty"`
	TBS              string `json:"tbs,omitempty"` // qdr:h, qdr:d, qdr:w, qdr:m, qdr:y
	QuickSearch      bool   `json:"quick_search,omitempty"`
}

// ScrapeOptions are optional /scrape fields.
type ScrapeOptions struct {
	ReturnFormat    string `json:"return_format,omitempty"` // markdown (default here), raw, text, html2text, ...
	Request         string `json:"request,omitempty"`       // smart, http, browser, chrome
	Readability     bool   `json:"readability,omitempty"`
	Stealth         bool   `json:"stealth,omitempty"`
	RootSelector    string `json:"root_selector,omitempty"`
	ExcludeSelector string `json:"exclude_selector,omitempty"`
	CountryCode     string `json:"country_code,omitempty"`
	RequestTimeout  int    `json:"request_timeout,omitempty"` // seconds, 5-255
}

type pageResult struct {
	URL     string          `json:"url"`
	Content json.RawMessage `json:"content"`
	Status  int             `json:"status"`
	Error   string          `json:"error"`
}

// Search implements ami.Searcher with POST /search.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		Search string `json:"search"`
		Num    int    `json:"num,omitempty"`
		*SearchOptions
	}{req.Query, req.Limit, o}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/search", nil, body, nil)
	if err != nil {
		return nil, err
	}

	res := &ami.SearchResponse{Raw: raw}
	// fetch_page_content returns an array of scraped pages; otherwise an object of links.
	if t := bytes.TrimSpace(raw); len(t) > 0 && t[0] == '[' {
		var pages []pageResult
		if err := json.Unmarshal(raw, &pages); err != nil {
			return nil, fmt.Errorf("%s: decode response: %w", provider, err)
		}

		for _, p := range pages {
			res.Results = append(res.Results, ami.Result{URL: p.URL, Content: httpx.Text(p.Content)})
		}

		return res, nil
	}

	var out struct {
		Content []struct {
			Title       string `json:"title"`
			Description string `json:"description"`
			URL         string `json:"url"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("%s: decode response: %w", provider, err)
	}

	for _, r := range out.Content {
		res.Results = append(res.Results, ami.Result{Title: r.Title, URL: r.URL, Snippet: r.Description})
	}

	return res, nil
}

// Scrape implements ami.Scraper with POST /scrape.
func (c *Client) Scrape(ctx context.Context, req ami.ScrapeRequest) (*ami.Page, error) {
	o, err := httpx.Opts[ScrapeOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		URL string `json:"url"`
		ScrapeOptions
	}{URL: req.URL}

	if o != nil {
		body.ScrapeOptions = *o
	}

	if body.ReturnFormat == "" {
		body.ReturnFormat = "markdown"
	}

	var out []pageResult
	raw, err := c.hc.Do(ctx, "POST", c.base+"/scrape", nil, body, &out)
	if err != nil {
		return nil, err
	}

	if len(out) == 0 {
		return nil, httpx.Failed(provider, req.URL, "no content returned")
	}

	p := out[0]
	if p.Error != "" || p.Status >= 400 {
		return nil, httpx.Failed(provider, req.URL, fmt.Sprintf("%s (HTTP %d)", p.Error, p.Status))
	}

	return &ami.Page{URL: p.URL, Content: httpx.Text(p.Content), Raw: raw}, nil
}
