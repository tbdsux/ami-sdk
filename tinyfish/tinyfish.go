// Package tinyfish is a client for TinyFish's search, fetch and research APIs.
// Docs: https://docs.tinyfish.ai/api-reference/search-the-web
package tinyfish

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const provider = "tinyfish"

// Client implements ami.Searcher, ami.Scraper and ami.Researcher.
type Client struct {
	hc                                  *httpx.Client
	searchBase, fetchBase, researchBase string
}

var (
	_ ami.Searcher = (*Client)(nil)
	_ ami.Scraper  = (*Client)(nil)
)

// New returns a client authenticated with cfg.APIKey. cfg.BaseURL replaces the
// search, fetch and research hosts.
func New(cfg ami.Config) *Client {
	return &Client{
		hc:           httpx.New(provider, cfg, httpx.H("X-API-Key", cfg.APIKey)),
		searchBase:   cfg.Base("https://api.search.tinyfish.ai"),
		fetchBase:    cfg.Base("https://api.fetch.tinyfish.ai"),
		researchBase: cfg.Base("https://agent.tinyfish.ai"),
	}
}

// SearchOptions are optional search query parameters. The API has no result
// count, so SearchRequest.Limit truncates client-side.
type SearchOptions struct {
	Purpose        string // goal used for ranking
	Location       string // country code
	Language       string
	IncludeDomains []string
	ExcludeDomains []string
	DomainType     string // web, news, research_paper
	AfterDate      string // YYYY-MM-DD
	BeforeDate     string
	RecencyMinutes int
	Page           int // 0-10
}

// ScrapeOptions are optional fetch fields.
type ScrapeOptions struct {
	Format           string   `json:"format,omitempty"` // markdown (default), html, json
	Purpose          string   `json:"purpose,omitempty"`
	TTL              *int     `json:"ttl,omitempty"` // cache tolerance in seconds, 0 prefers live
	PerURLTimeoutMs  int      `json:"per_url_timeout_ms,omitempty"`
	IncludeSelectors []string `json:"include_selectors,omitempty"`
	ExcludeSelectors []string `json:"exclude_selectors,omitempty"`
}

// Search implements ami.Searcher.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	q := url.Values{"query": {req.Query}}
	if o != nil {
		set := func(k, v string) {
			if v != "" {
				q.Set(k, v)
			}
		}

		set("purpose", o.Purpose)
		set("location", o.Location)
		set("language", o.Language)
		set("include_domains", strings.Join(o.IncludeDomains, ","))
		set("exclude_domains", strings.Join(o.ExcludeDomains, ","))
		set("domain_type", o.DomainType)
		set("after_date", o.AfterDate)
		set("before_date", o.BeforeDate)

		if o.RecencyMinutes > 0 {
			q.Set("recency_minutes", strconv.Itoa(o.RecencyMinutes))
		}

		if o.Page > 0 {
			q.Set("page", strconv.Itoa(o.Page))
		}
	}

	var out struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Snippet string `json:"snippet"`
		} `json:"results"`
	}

	raw, err := c.hc.Do(ctx, "GET", c.searchBase+"/?"+q.Encode(), nil, nil, &out)
	if err != nil {
		return nil, err
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, r := range out.Results {
		if req.Limit > 0 && len(res.Results) == req.Limit {
			break
		}

		res.Results = append(res.Results, ami.Result{Title: r.Title, URL: r.URL, Snippet: r.Snippet})
	}

	return res, nil
}

// Scrape implements ami.Scraper.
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
		Results []struct {
			URL      string          `json:"url"`
			FinalURL string          `json:"final_url"`
			Title    string          `json:"title"`
			Text     json.RawMessage `json:"text"` // an object when format is json
		} `json:"results"`
		Errors []struct {
			Error  string `json:"error"`
			Status int    `json:"status"`
		} `json:"errors"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.fetchBase+"/", nil, body, &out)
	if err != nil {
		return nil, err
	}

	if len(out.Results) == 0 {
		reason := "no content returned"
		if len(out.Errors) > 0 {
			reason = fmt.Sprintf("%s (HTTP %d)", out.Errors[0].Error, out.Errors[0].Status)
		}

		return nil, httpx.Failed(provider, req.URL, reason)
	}

	r := out.Results[0]
	return &ami.Page{URL: cmp.Or(r.FinalURL, r.URL), Title: r.Title, Content: httpx.Text(r.Text), Raw: raw}, nil
}
