// Package olostep is a client for Olostep's searches, scrapes and answers APIs.
// Docs: https://docs.olostep.com/api-reference/scrapes/create
package olostep

import (
	"cmp"
	"context"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "olostep"
	defaultBase = "https://api.olostep.com"
)

// Client implements ami.Searcher, ami.Scraper and ami.Answerer.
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

// SearchOptions are optional /searches fields.
type SearchOptions struct {
	IncludeDomains []string `json:"include_domains,omitempty"`
	ExcludeDomains []string `json:"exclude_domains,omitempty"`
	FastMode       bool     `json:"fast_mode,omitempty"`
	// ScrapeOptions fills Result.Content, e.g. &SearchScrape{Formats: []string{"markdown"}}.
	ScrapeOptions *SearchScrape `json:"scrape_options,omitempty"`
}

// SearchScrape asks search to scrape each result into Result.Content.
type SearchScrape struct {
	Formats []string `json:"formats,omitempty"` // markdown, html
	Timeout int      `json:"timeout,omitempty"` // seconds, 1-60
}

// ScrapeOptions are optional /scrapes fields.
type ScrapeOptions struct {
	Formats            []string `json:"formats,omitempty"`              // default ["markdown"] here
	WaitBeforeScraping int      `json:"wait_before_scraping,omitempty"` // ms
	Country            string   `json:"country,omitempty"`
	RemoveCSSSelectors string   `json:"remove_css_selectors,omitempty"` // default, none, or a JSON array string
	RemoveImages       bool     `json:"remove_images,omitempty"`
}

// Search implements ami.Searcher with POST /v1/searches.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		Query string `json:"query"`
		Limit int    `json:"limit,omitempty"`
		*SearchOptions
	}{req.Query, req.Limit, o}

	var out struct {
		Result struct {
			Links []struct {
				URL             string `json:"url"`
				Title           string `json:"title"`
				Description     string `json:"description"`
				MarkdownContent string `json:"markdown_content"`
				HTMLContent     string `json:"html_content"`
			} `json:"links"`
		} `json:"result"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/searches", nil, body, &out)
	if err != nil {
		return nil, err
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, l := range out.Result.Links {
		res.Results = append(res.Results, ami.Result{
			Title: l.Title, URL: l.URL, Snippet: l.Description, Content: cmp.Or(l.MarkdownContent, l.HTMLContent),
		})
	}

	return res, nil
}

// Scrape implements ami.Scraper with POST /v1/scrapes.
func (c *Client) Scrape(ctx context.Context, req ami.ScrapeRequest) (*ami.Page, error) {
	o, err := httpx.Opts[ScrapeOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		URL string `json:"url_to_scrape"`
		ScrapeOptions
	}{URL: req.URL}

	if o != nil {
		body.ScrapeOptions = *o
	}

	if len(body.Formats) == 0 {
		body.Formats = []string{"markdown"}
	}

	var out struct {
		Result struct {
			MarkdownContent string `json:"markdown_content"`
			TextContent     string `json:"text_content"`
			HTMLContent     string `json:"html_content"`
			PageMetadata    struct {
				Title string `json:"title"`
			} `json:"page_metadata"`
		} `json:"result"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/scrapes", nil, body, &out)
	if err != nil {
		return nil, err
	}

	r := out.Result
	return &ami.Page{
		URL:     req.URL,
		Title:   r.PageMetadata.Title,
		Content: cmp.Or(r.MarkdownContent, r.TextContent, r.HTMLContent),
		Raw:     raw,
	}, nil
}
