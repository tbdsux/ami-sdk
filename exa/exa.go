// Package exa is a client for Exa's search, contents, answer and agent (research) APIs.
// Docs: https://docs.exa.ai/reference/search
package exa

import (
	"context"
	"fmt"
	"strings"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "exa"
	defaultBase = "https://api.exa.ai"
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

// SearchOptions are optional /search fields.
type SearchOptions struct {
	Type               string   `json:"type,omitempty"` // auto, lite, deep-lite, deep
	Category           string   `json:"category,omitempty"`
	IncludeDomains     []string `json:"includeDomains,omitempty"`
	ExcludeDomains     []string `json:"excludeDomains,omitempty"`
	StartPublishedDate string   `json:"startPublishedDate,omitempty"`
	EndPublishedDate   string   `json:"endPublishedDate,omitempty"`
	UserLocation       string   `json:"userLocation,omitempty"`
	// Contents asks for page content: Text fills Result.Content, Highlights or Summary fill Result.Snippet.
	Contents *Contents `json:"contents,omitempty"`
}

// Contents selects page content. Text, Highlights and Summary take true or an
// options object such as map[string]any{"maxCharacters": 2000}.
type Contents struct {
	Text             any  `json:"text,omitempty"`
	Highlights       any  `json:"highlights,omitempty"`
	Summary          any  `json:"summary,omitempty"`
	MaxAgeHours      *int `json:"maxAgeHours,omitempty"` // 0 = live crawl, -1 = cache only
	LivecrawlTimeout int  `json:"livecrawlTimeout,omitempty"`
}

// ScrapeOptions are the /contents fields. Without options, Text is true.
type ScrapeOptions = Contents

type result struct {
	Title      string   `json:"title"`
	URL        string   `json:"url"`
	Text       string   `json:"text"`
	Highlights []string `json:"highlights"`
	Summary    string   `json:"summary"`
}

// Search implements ami.Searcher with POST /search.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		Query      string `json:"query"`
		NumResults int    `json:"numResults,omitempty"`
		*SearchOptions
	}{req.Query, req.Limit, o}

	var out struct {
		Results []result `json:"results"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/search", nil, body, &out)
	if err != nil {
		return nil, err
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, r := range out.Results {
		snippet := r.Summary
		if len(r.Highlights) > 0 {
			snippet = strings.Join(r.Highlights, "\n")
		}

		res.Results = append(res.Results, ami.Result{Title: r.Title, URL: r.URL, Snippet: snippet, Content: r.Text})
	}

	return res, nil
}

// Scrape implements ami.Scraper with POST /contents.
func (c *Client) Scrape(ctx context.Context, req ami.ScrapeRequest) (*ami.Page, error) {
	o, err := httpx.Opts[ScrapeOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	if o == nil {
		o = &Contents{Text: true}
	}

	body := struct {
		URLs []string `json:"urls"`
		*Contents
	}{[]string{req.URL}, o}

	var out struct {
		Results  []result `json:"results"`
		Statuses []struct {
			Error *struct {
				Tag            string `json:"tag"`
				HTTPStatusCode int    `json:"httpStatusCode"`
			} `json:"error"`
		} `json:"statuses"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/contents", nil, body, &out)
	if err != nil {
		return nil, err
	}

	if len(out.Results) == 0 {
		reason := "no content returned"
		if len(out.Statuses) > 0 && out.Statuses[0].Error != nil {
			e := out.Statuses[0].Error
			reason = fmt.Sprintf("%s (HTTP %d)", e.Tag, e.HTTPStatusCode)
		}

		return nil, httpx.Failed(provider, req.URL, reason)
	}

	r := out.Results[0]
	return &ami.Page{URL: r.URL, Title: r.Title, Content: r.Text, Raw: raw}, nil
}
