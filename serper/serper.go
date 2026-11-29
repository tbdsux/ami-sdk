// Package serper is a client for Serper's Google search and scrape APIs.
// Docs: https://serper.dev/playground
package serper

import (
	"cmp"
	"context"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const provider = "serper"

// Client implements ami.Searcher and ami.Scraper.
type Client struct {
	hc                     *httpx.Client
	searchBase, scrapeBase string
}

var (
	_ ami.Searcher = (*Client)(nil)
	_ ami.Scraper  = (*Client)(nil)
)

// New returns a client authenticated with cfg.APIKey. cfg.BaseURL replaces both the search and scrape hosts.
func New(cfg ami.Config) *Client {
	return &Client{
		hc:         httpx.New(provider, cfg, httpx.H("X-API-KEY", cfg.APIKey)),
		searchBase: cfg.Base("https://google.serper.dev"),
		scrapeBase: cfg.Base("https://scrape.serper.dev"),
	}
}

// SearchOptions are optional /search fields.
type SearchOptions struct {
	GL          string `json:"gl,omitempty"` // country, e.g. us
	HL          string `json:"hl,omitempty"` // language, e.g. en
	Location    string `json:"location,omitempty"`
	Page        int    `json:"page,omitempty"`
	TBS         string `json:"tbs,omitempty"` // time filter, e.g. qdr:d
	Autocorrect *bool  `json:"autocorrect,omitempty"`
}

// ScrapeOptions are optional scrape fields.
type ScrapeOptions struct {
	IncludeMarkdown *bool `json:"includeMarkdown,omitempty"` // default true here; false returns plain text
}

// Search implements ami.Searcher with POST /search.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		Q   string `json:"q"`
		Num int    `json:"num,omitempty"`
		*SearchOptions
	}{req.Query, req.Limit, o}

	var out struct {
		Organic []struct {
			Title   string `json:"title"`
			Link    string `json:"link"`
			Snippet string `json:"snippet"`
		} `json:"organic"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.searchBase+"/search", nil, body, &out)
	if err != nil {
		return nil, err
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, r := range out.Organic {
		res.Results = append(res.Results, ami.Result{Title: r.Title, URL: r.Link, Snippet: r.Snippet})
	}

	return res, nil
}

// shortcut: scrape field names come from third-party wrappers, not official docs; confirm with one live call.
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

	if body.IncludeMarkdown == nil {
		md := true
		body.IncludeMarkdown = &md
	}

	var out struct {
		Text     string `json:"text"`
		Markdown string `json:"markdown"`
		Metadata struct {
			Title string `json:"title"`
		} `json:"metadata"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.scrapeBase+"/", nil, body, &out)
	if err != nil {
		return nil, err
	}

	return &ami.Page{URL: req.URL, Title: out.Metadata.Title, Content: cmp.Or(out.Markdown, out.Text), Raw: raw}, nil
}
