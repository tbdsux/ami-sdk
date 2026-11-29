// Package searxng is a client for a self-hosted SearXNG instance's JSON search API (search only).
// The instance must list json under search.formats in settings.yml.
// Docs: https://docs.searxng.org/dev/search_api.html
package searxng

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const provider = "searxng"

// Client implements ami.Searcher.
type Client struct {
	hc   *httpx.Client
	base string
}

var _ ami.Searcher = (*Client)(nil)

// New returns a client for the instance at cfg.BaseURL, e.g. "http://localhost:8080".
// SearXNG has no API key, so cfg.APIKey is ignored; if a reverse proxy adds auth,
// set headers with a custom transport in cfg.HTTPClient.
func New(cfg ami.Config) *Client {
	return &Client{hc: httpx.New(provider, cfg, nil), base: cfg.BaseURL}
}

// SearchOptions are optional query parameters. SearXNG has no result count,
// so SearchRequest.Limit truncates client-side.
type SearchOptions struct {
	Categories []string // e.g. general, news, science
	Engines    []string // e.g. duckduckgo, wikipedia
	Language   string
	PageNo     int    // default 1
	TimeRange  string // day, month, year
	SafeSearch *int   // 0, 1, 2
}

// Search implements ami.Searcher.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	if c.base == "" {
		return nil, fmt.Errorf("%s: base URL is required", provider)
	}

	q := searchQuery(req.Query, o)

	var out struct {
		Results []struct {
			URL     string `json:"url"`
			Title   string `json:"title"`
			Content string `json:"content"`
		} `json:"results"`
	}

	raw, err := c.hc.Do(ctx, "GET", c.base+"/search?"+q.Encode(), nil, nil, &out)
	var apiErr *ami.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == 403 {
		return nil, fmt.Errorf("%w (is json listed under search.formats in settings.yml?)", err)
	}

	if err != nil {
		return nil, err
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, r := range out.Results {
		if req.Limit > 0 && len(res.Results) == req.Limit {
			break
		}

		res.Results = append(res.Results, ami.Result{Title: r.Title, URL: r.URL, Snippet: r.Content})
	}

	return res, nil
}

// searchQuery builds the query string, always asking for JSON.
func searchQuery(query string, o *SearchOptions) url.Values {
	q := url.Values{"q": {query}, "format": {"json"}}
	if o == nil {
		return q
	}

	for k, v := range map[string][]string{"categories": o.Categories, "engines": o.Engines} {
		if len(v) > 0 {
			q.Set(k, strings.Join(v, ","))
		}
	}

	if o.Language != "" {
		q.Set("language", o.Language)
	}

	if o.TimeRange != "" {
		q.Set("time_range", o.TimeRange)
	}

	if o.PageNo > 0 {
		q.Set("pageno", strconv.Itoa(o.PageNo))
	}

	if o.SafeSearch != nil {
		q.Set("safesearch", strconv.Itoa(*o.SafeSearch))
	}

	return q
}
