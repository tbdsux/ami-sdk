// Package brightdata is a client for Bright Data's direct request API: a SERP
// zone for Google search and a Web Unlocker zone for scraping. Unlocking can
// take up to ~150 s, so give ctx a deadline of at least 160 s.
// Docs: https://docs.brightdata.com/api-reference/rest-api/unlocker/unlock-website
package brightdata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "brightdata"
	defaultBase = "https://api.brightdata.com"
)

// Client implements ami.Searcher and ami.Scraper.
type Client struct {
	hc                     *httpx.Client
	base                   string
	serpZone, unlockerZone string
}

var (
	_ ami.Searcher = (*Client)(nil)
	_ ami.Scraper  = (*Client)(nil)
)

// Config configures New. SerpZone is used by Search and UnlockerZone by Scrape;
// leave empty the one you don't use.
type Config struct {
	APIKey       string
	SerpZone     string
	UnlockerZone string
	// HTTPClient defaults to http.DefaultClient. Use its Transport for retries or rate limits.
	HTTPClient *http.Client
	// BaseURL replaces the API host (for tests and proxies).
	BaseURL string
}

// New returns a client authenticated with cfg.APIKey.
func New(cfg Config) *Client {
	shared := ami.Config{HTTPClient: cfg.HTTPClient, BaseURL: cfg.BaseURL}
	auth := httpx.H("Authorization", "Bearer "+cfg.APIKey)
	return &Client{
		hc:           httpx.New(provider, shared, auth),
		base:         shared.Base(defaultBase),
		serpZone:     cfg.SerpZone,
		unlockerZone: cfg.UnlockerZone,
	}
}

// SearchOptions are optional Google parameters. Google no longer honours a
// result count, so SearchRequest.Limit truncates client-side (about 10 per page).
type SearchOptions struct {
	GL      string // Google country, e.g. us
	HL      string // Google language, e.g. en
	TBS     string // time filter, e.g. qdr:d
	Start   int    // result offset: 0, 10, 20, ...
	Country string // proxy location, 2-letter code
}

// ScrapeOptions are optional Web Unlocker fields.
type ScrapeOptions struct {
	Country string // proxy location, 2-letter code
	Render  bool   // force JavaScript rendering
}

type request struct {
	Zone       string `json:"zone"`
	URL        string `json:"url"`
	Format     string `json:"format"`
	DataFormat string `json:"data_format,omitempty"`
	Country    string `json:"country,omitempty"`
	Render     string `json:"render,omitempty"`
}

// do sends a request and reports failures that arrive as HTTP 200 with x-brd-* headers.
func (c *Client) do(ctx context.Context, body request, out any) (json.RawMessage, error) {
	// Scrape returns markdown, not JSON, so don't ask for application/json.
	raw, h, err := c.hc.DoHeader(ctx, "POST", c.base+"/request", http.Header{"Accept": {"*/*"}}, body, out)
	if err != nil {
		return nil, err
	}

	if reason := brdError(h); reason != "" {
		return nil, httpx.Failed(provider, body.URL, reason)
	}

	return raw, nil
}

func brdError(h http.Header) string {
	if msg := h.Get("X-Brd-Error"); msg != "" {
		return msg
	}

	if s, _ := strconv.Atoi(h.Get("X-Brd-Status-Code")); s >= 400 {
		return fmt.Sprintf("target returned HTTP %d", s)
	}

	return ""
}

// Search implements ami.Searcher.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	if c.serpZone == "" {
		return nil, fmt.Errorf("%s: SERP zone is required for Search", provider)
	}

	params := url.Values{"brd_json": {"1"}}
	body := request{Zone: c.serpZone, Format: "raw"}
	if o != nil {
		for k, v := range map[string]string{"gl": o.GL, "hl": o.HL, "tbs": o.TBS} {
			if v != "" {
				params.Set(k, v)
			}
		}

		if o.Start > 0 {
			params.Set("start", strconv.Itoa(o.Start))
		}

		body.Country = o.Country
	}

	// Bright Data requires q to be the first parameter.
	body.URL = "https://www.google.com/search?q=" + url.QueryEscape(req.Query) + "&" + params.Encode()
	var out serpResponse
	raw, err := c.do(ctx, body, &out)
	if err != nil {
		return nil, err
	}

	// shortcut: docs don't say whether parsed JSON is bare or wrapped in {"body": "..."};
	// accept both until a live call confirms.
	if len(out.Organic) == 0 && out.Body != "" {
		if err := json.Unmarshal([]byte(out.Body), &out); err != nil {
			return nil, fmt.Errorf("%s: decode response body: %w", provider, err)
		}
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, r := range out.Organic {
		if req.Limit > 0 && len(res.Results) == req.Limit {
			break
		}

		res.Results = append(res.Results, ami.Result{Title: r.Title, URL: r.Link, Snippet: r.Description})
	}

	return res, nil
}

type serpResponse struct {
	Organic []struct {
		Title       string `json:"title"`
		Link        string `json:"link"`
		Description string `json:"description"`
	} `json:"organic"`
	Body string `json:"body"`
}

// Scrape returns the page as markdown. Page.Raw holds the markdown as a JSON string.
func (c *Client) Scrape(ctx context.Context, req ami.ScrapeRequest) (*ami.Page, error) {
	o, err := httpx.Opts[ScrapeOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	if c.unlockerZone == "" {
		return nil, fmt.Errorf("%s: Web Unlocker zone is required for Scrape", provider)
	}

	body := request{Zone: c.unlockerZone, URL: req.URL, Format: "raw", DataFormat: "markdown"}
	if o != nil {
		body.Country = o.Country
		if o.Render {
			body.Render = "true"
		}
	}

	md, err := c.do(ctx, body, nil) // raw format returns the markdown itself, not JSON
	if err != nil {
		return nil, err
	}

	raw, _ := json.Marshal(string(md)) // keep Raw valid JSON
	return &ami.Page{URL: req.URL, Content: string(md), Raw: raw}, nil
}
