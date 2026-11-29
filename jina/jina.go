// Package jina is a client for Jina's Reader (r.jina.ai), search (s.jina.ai)
// and DeepSearch (deepsearch.jina.ai) APIs.
// Docs: https://github.com/jina-ai/reader
package jina

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"strconv"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const provider = "jina"

// Client implements ami.Searcher, ami.Scraper and ami.Researcher (plus its stream).
type Client struct {
	hc                               *httpx.Client
	searchBase, readerBase, deepBase string
}

var (
	_ ami.Searcher = (*Client)(nil)
	_ ami.Scraper  = (*Client)(nil)
)

// New returns a client. cfg.APIKey may be empty for Scrape (lower rate limit);
// Search and Research require one. cfg.BaseURL replaces all three hosts.
func New(cfg ami.Config) *Client {
	h := http.Header{}
	if cfg.APIKey != "" {
		h.Set("Authorization", "Bearer "+cfg.APIKey)
	}

	return &Client{
		hc:         httpx.New(provider, cfg, h),
		searchBase: cfg.Base("https://s.jina.ai"),
		readerBase: cfg.Base("https://r.jina.ai"),
		deepBase:   cfg.Base("https://deepsearch.jina.ai"),
	}
}

// Options map to Jina's X- request headers and work for both Search and Scrape.
// Search has no result-count parameter, so SearchRequest.Limit truncates client-side.
type Options struct {
	RespondWith     string   // X-Respond-With: markdown, html, text, no-content, ...
	Engine          string   // X-Engine: browser, curl, auto
	TargetSelector  string   // X-Target-Selector
	WaitForSelector string   // X-Wait-For-Selector
	RetainImages    string   // X-Retain-Images: all, none, alt
	Timeout         int      // X-Timeout, seconds
	NoCache         bool     // X-No-Cache
	Sites           []string // Search only: restrict results to these sites
}

// SearchOptions and ScrapeOptions are both Options, named to match the other providers.
type (
	SearchOptions = Options
	ScrapeOptions = Options
)

func (o *Options) header() http.Header {
	h := http.Header{}
	if o == nil {
		return h
	}

	set := func(k, v string) {
		if v != "" {
			h.Set(k, v)
		}
	}

	set("X-Respond-With", o.RespondWith)
	set("X-Engine", o.Engine)
	set("X-Target-Selector", o.TargetSelector)
	set("X-Wait-For-Selector", o.WaitForSelector)
	set("X-Retain-Images", o.RetainImages)

	if o.Timeout > 0 {
		h.Set("X-Timeout", strconv.Itoa(o.Timeout))
	}

	if o.NoCache {
		h.Set("X-No-Cache", "true")
	}

	return h
}

type page struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
	Content     string `json:"content"`
}

// Search implements ami.Searcher.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[Options](provider, req.Options)
	if err != nil {
		return nil, err
	}

	u := c.searchBase + "/" + url.PathEscape(req.Query)
	if o != nil && len(o.Sites) > 0 {
		u += "?" + url.Values{"site": o.Sites}.Encode()
	}

	var out struct {
		Data []page `json:"data"`
	}

	raw, err := c.hc.Do(ctx, "GET", u, o.header(), nil, &out)
	if err != nil {
		return nil, err
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, p := range out.Data {
		if req.Limit > 0 && len(res.Results) == req.Limit {
			break
		}

		res.Results = append(res.Results, ami.Result{
			Title:   p.Title,
			URL:     p.URL,
			Snippet: p.Description,
			Content: p.Content,
		})
	}

	return res, nil
}

// Scrape implements ami.Scraper.
func (c *Client) Scrape(ctx context.Context, req ami.ScrapeRequest) (*ami.Page, error) {
	o, err := httpx.Opts[Options](provider, req.Options)
	if err != nil {
		return nil, err
	}

	// POST keeps #fragments that a GET path would drop.
	body := map[string]string{"url": req.URL}
	var out struct {
		Data page `json:"data"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.readerBase+"/", o.header(), body, &out)
	if err != nil {
		return nil, err
	}

	return &ami.Page{
		URL:     cmp.Or(out.Data.URL, req.URL),
		Title:   out.Data.Title,
		Content: out.Data.Content,
		Raw:     raw,
	}, nil
}
