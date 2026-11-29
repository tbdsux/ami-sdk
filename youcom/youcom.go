// Package youcom is a client for You.com's search, extract, answer and research APIs.
// Docs: https://you.com/docs/api-reference/search/v1-search
package youcom

import (
	"cmp"
	"context"
	"strings"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "you.com"
	defaultBase = "https://ydc-index.io"
)

// Client implements ami.Searcher, ami.Scraper, ami.Answerer and ami.Researcher.
type Client struct {
	hc                 *httpx.Client
	base, researchBase string
}

var (
	_ ami.Searcher = (*Client)(nil)
	_ ami.Scraper  = (*Client)(nil)
)

// New returns a client authenticated with cfg.APIKey. cfg.BaseURL replaces both the
// search host (ydc-index.io) and the research host (api.you.com).
func New(cfg ami.Config) *Client {
	return &Client{
		hc:           httpx.New(provider, cfg, httpx.H("X-API-Key", cfg.APIKey)),
		base:         cfg.Base(defaultBase),
		researchBase: cfg.Base("https://api.you.com"),
	}
}

// SearchOptions are optional /search fields.
type SearchOptions struct {
	Freshness      string   `json:"freshness,omitempty"` // day, week, month, year, or YYYY-MM-DDtoYYYY-MM-DD
	Country        string   `json:"country,omitempty"`
	Language       string   `json:"language,omitempty"`
	IncludeDomains []string `json:"include_domains,omitempty"` // not combinable with ExcludeDomains
	ExcludeDomains []string `json:"exclude_domains,omitempty"`
	SafeSearch     string   `json:"safesearch,omitempty"` // off, moderate, strict
	Offset         int      `json:"offset,omitempty"`
	// Extraction fills Result.Content, e.g. &Extraction{ExtractionMode: "full_page"}.
	Extraction   *Extraction `json:"extraction,omitempty"`
	CrawlTimeout int         `json:"crawl_timeout,omitempty"` // seconds, not valid with highlights
}

// Extraction asks search to put page content in Result.Content.
type Extraction struct {
	ExtractionMode   string `json:"extraction_mode,omitempty"`   // highlights or full_page
	ExtractionSource string `json:"extraction_source,omitempty"` // blend, cache, fetch (full_page only)
}

// ScrapeOptions are optional /extract fields. The API rejects unknown fields.
type ScrapeOptions struct {
	FullPage         *FullPage `json:"full_page,omitempty"`
	ExtractionSource string    `json:"extraction_source,omitempty"` // blend (default), cache, fetch
	Timeout          int       `json:"timeout,omitempty"`           // seconds, 2-100
}

// FullPage picks the formats Scrape returns.
type FullPage struct {
	ExtractionFormats []string `json:"extraction_formats,omitempty"` // markdown (default), html
}

// Search implements ami.Searcher with POST /v1/search.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		Query string `json:"query"`
		Count int    `json:"count,omitempty"`
		*SearchOptions
	}{req.Query, req.Limit, o}

	var out struct {
		Results struct {
			Web []struct {
				URL         string   `json:"url"`
				Title       string   `json:"title"`
				Description string   `json:"description"`
				Snippets    []string `json:"snippets"`
				Contents    struct {
					Highlights []string `json:"highlights"`
					Markdown   string   `json:"markdown"`
					HTML       string   `json:"html"`
				} `json:"contents"`
			} `json:"web"`
		} `json:"results"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/search", nil, body, &out)
	if err != nil {
		return nil, err
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, r := range out.Results.Web {
		res.Results = append(res.Results, ami.Result{
			Title:   r.Title,
			URL:     r.URL,
			Snippet: cmp.Or(r.Description, strings.Join(r.Snippets, "\n"), strings.Join(r.Contents.Highlights, "\n")),
			Content: cmp.Or(r.Contents.Markdown, r.Contents.HTML),
		})
	}

	return res, nil
}

// Scrape implements ami.Scraper with POST /v1/extract.
func (c *Client) Scrape(ctx context.Context, req ami.ScrapeRequest) (*ami.Page, error) {
	o, err := httpx.Opts[ScrapeOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		URL string `json:"url"`
		*ScrapeOptions
	}{req.URL, o}

	var out struct {
		URL      string `json:"url"`
		Title    string `json:"title"`
		Contents struct {
			FullPage struct {
				Markdown string `json:"markdown"`
				HTML     string `json:"html"`
			} `json:"full_page"`
		} `json:"contents"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/extract", nil, body, &out)
	if err != nil {
		return nil, err
	}

	fp := out.Contents.FullPage
	return &ami.Page{
		URL:     cmp.Or(out.URL, req.URL),
		Title:   out.Title,
		Content: cmp.Or(fp.Markdown, fp.HTML),
		Raw:     raw,
	}, nil
}
