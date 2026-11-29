// Package brave is a client for the Brave Search web search API and its AI Grounding
// (answers and research) API.
// Docs: https://api-dashboard.search.brave.com/app/documentation/web-search/get-started
package brave

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "brave"
	defaultBase = "https://api.search.brave.com"
)

// Client implements ami.Searcher, ami.Answerer and ami.Researcher, plus their streams.
type Client struct {
	hc   *httpx.Client
	base string
}

var _ ami.Searcher = (*Client)(nil)

// New returns a client authenticated with cfg.APIKey.
func New(cfg ami.Config) *Client {
	auth := httpx.H("X-Subscription-Token", cfg.APIKey)
	return &Client{hc: httpx.New(provider, cfg, auth), base: cfg.Base(defaultBase)}
}

// SearchOptions are optional query parameters. Domain filters go in the query
// itself (site:go.dev, -site:example.com). SearchRequest.Limit maxes out at 20.
type SearchOptions struct {
	Freshness  string // pd, pw, pm, py, or YYYY-MM-DDtoYYYY-MM-DD
	Country    string // 2-letter code
	SearchLang string
	SafeSearch string // off, moderate (default), strict
	Offset     int    // page index, 0-9
	// ExtraSnippets appends up to 5 more excerpts per result to Result.Snippet.
	ExtraSnippets bool
}

// Search implements ami.Searcher.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	// Web results only, without <strong> highlight markup in snippets.
	q := url.Values{"q": {req.Query}, "result_filter": {"web"}, "text_decorations": {"false"}}
	if req.Limit > 0 {
		q.Set("count", strconv.Itoa(req.Limit))
	}

	if o != nil {
		set := func(k, v string) {
			if v != "" {
				q.Set(k, v)
			}
		}

		set("freshness", o.Freshness)
		set("country", o.Country)
		set("search_lang", o.SearchLang)
		set("safesearch", o.SafeSearch)

		if o.Offset > 0 {
			q.Set("offset", strconv.Itoa(o.Offset))
		}

		if o.ExtraSnippets {
			q.Set("extra_snippets", "true")
		}
	}

	var out struct {
		Web struct {
			Results []struct {
				Title         string   `json:"title"`
				URL           string   `json:"url"`
				Description   string   `json:"description"`
				ExtraSnippets []string `json:"extra_snippets"`
			} `json:"results"`
		} `json:"web"`
	}

	raw, err := c.hc.Do(ctx, "GET", c.base+"/res/v1/web/search?"+q.Encode(), nil, nil, &out)
	if err != nil {
		return nil, err
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, r := range out.Web.Results {
		snippet := strings.Join(append([]string{r.Description}, r.ExtraSnippets...), "\n")
		res.Results = append(res.Results, ami.Result{Title: r.Title, URL: r.URL, Snippet: snippet})
	}

	return res, nil
}
