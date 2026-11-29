// Package serpapi is a client for SerpApi's search engine results API (search only).
// Docs: https://serpapi.com/search-api
package serpapi

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "serpapi"
	defaultBase = "https://serpapi.com"
)

// Client implements ami.Searcher.
type Client struct {
	hc     *httpx.Client
	base   string
	apiKey string
}

var _ ami.Searcher = (*Client)(nil)

// New returns a client authenticated with cfg.APIKey. SerpApi only accepts the key
// as a URL parameter; this library strips query strings from network errors so it
// isn't leaked into logs, but don't log request URLs from a custom transport.
func New(cfg ami.Config) *Client {
	return &Client{hc: httpx.New(provider, cfg, nil), base: cfg.Base(defaultBase), apiKey: cfg.APIKey}
}

// SearchOptions are optional query parameters. Google no longer honours a
// result count, so SearchRequest.Limit truncates client-side (about 10 per page).
type SearchOptions struct {
	// Engine is google (default) or another engine that takes q and returns
	// organic_results, such as bing, duckduckgo or baidu.
	Engine       string
	Location     string // city-level, e.g. "Austin, Texas"
	GL           string // country, e.g. us
	HL           string // language, e.g. en
	GoogleDomain string // default google.com
	TBS          string // advanced filters, e.g. qdr:w
	Safe         string // active or off
	Start        int    // result offset: 0, 10, 20, ...
	Device       string // desktop, tablet, mobile
	NoCache      bool   // skip SerpApi's 1-hour cache
}

// Search implements ami.Searcher.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	q := searchQuery(req.Query, c.apiKey, o)

	var out struct {
		SearchMetadata struct {
			Status string `json:"status"`
		} `json:"search_metadata"`
		Error          string `json:"error"`
		OrganicResults []struct {
			Title   string `json:"title"`
			Link    string `json:"link"`
			Snippet string `json:"snippet"`
		} `json:"organic_results"`
	}

	raw, err := c.hc.Do(ctx, "GET", c.base+"/search.json?"+q.Encode(), nil, nil, &out)
	if err != nil {
		return nil, err
	}

	// A 200 with an error and status Success just means no results.
	if out.SearchMetadata.Status == "Error" {
		return nil, fmt.Errorf("%s: %s", provider, out.Error)
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, r := range out.OrganicResults {
		if req.Limit > 0 && len(res.Results) == req.Limit {
			break
		}

		res.Results = append(res.Results, ami.Result{Title: r.Title, URL: r.Link, Snippet: r.Snippet})
	}

	return res, nil
}

// searchQuery builds the query string. SerpApi only accepts the key as a URL parameter.
func searchQuery(query, apiKey string, o *SearchOptions) url.Values {
	q := url.Values{"engine": {"google"}, "q": {query}, "api_key": {apiKey}}
	if o == nil {
		return q
	}

	set := func(k, v string) {
		if v != "" {
			q.Set(k, v)
		}
	}

	set("engine", o.Engine)
	set("location", o.Location)
	set("gl", o.GL)
	set("hl", o.HL)
	set("google_domain", o.GoogleDomain)
	set("tbs", o.TBS)
	set("safe", o.Safe)
	set("device", o.Device)

	if o.Start > 0 {
		q.Set("start", strconv.Itoa(o.Start))
	}

	if o.NoCache {
		q.Set("no_cache", "true")
	}

	return q
}
