// Package browserbase is a client for Browserbase's search and fetch APIs.
// Docs: https://docs.browserbase.com/reference/api/web-search
package browserbase

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "browserbase"
	defaultBase = "https://api.browserbase.com"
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
	return &Client{hc: httpx.New(provider, cfg, httpx.H("X-BB-API-Key", cfg.APIKey)), base: cfg.Base(defaultBase)}
}

// SearchOptions are optional /search fields.
type SearchOptions struct {
	IncludeDomains     []string `json:"includeDomains,omitempty"`
	ExcludeDomains     []string `json:"excludeDomains,omitempty"`
	StartPublishedDate string   `json:"startPublishedDate,omitempty"` // RFC 3339
	EndPublishedDate   string   `json:"endPublishedDate,omitempty"`
	Category           string   `json:"category,omitempty"` // exa provider only
	UserLocation       string   `json:"userLocation,omitempty"`
	Objective          string   `json:"objective,omitempty"`
	MaxAgeHours        int      `json:"maxAgeHours,omitempty"`
	Provider           string   `json:"provider,omitempty"` // parallel (default) or exa
	Mode               string   `json:"mode,omitempty"`     // fast, advanced, deep-lite, deep
	// Excerpts fills Result.Snippet; the API returns no snippet without it.
	Excerpts bool `json:"excerpts,omitempty"`
}

// ScrapeOptions are optional /fetch fields.
type ScrapeOptions struct {
	Format           string   `json:"format,omitempty"`         // markdown (default here), raw, json
	Schema           any      `json:"schema,omitempty"`         // required for format json
	AllowRedirects   *bool    `json:"allowRedirects,omitempty"` // default true here
	AllowInsecureSSL bool     `json:"allowInsecureSsl,omitempty"`
	Proxies          bool     `json:"proxies,omitempty"`
	AllowedDomains   []string `json:"allowedDomains,omitempty"`
}

// Search implements ami.Searcher with POST /v1/search.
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

// Scrape implements ami.Scraper with POST /v1/fetch.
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

	if body.Format == "" {
		body.Format = "markdown"
	}

	if body.AllowRedirects == nil {
		follow := true
		body.AllowRedirects = &follow
	}

	var out struct {
		StatusCode int             `json:"statusCode"`
		Content    json.RawMessage `json:"content"` // an object when format is json
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/fetch", nil, body, &out)
	if err != nil {
		return nil, err
	}

	if out.StatusCode >= 400 {
		return nil, httpx.Failed(provider, req.URL, fmt.Sprintf("page returned HTTP %d", out.StatusCode))
	}

	return &ami.Page{URL: req.URL, Content: httpx.Text(out.Content), Raw: raw}, nil
}
