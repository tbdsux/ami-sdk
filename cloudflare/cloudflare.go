// Package cloudflare is a client for Cloudflare Browser Rendering's /markdown
// endpoint (scrape only). The API token needs the Browser Rendering - Edit permission.
// Docs: https://developers.cloudflare.com/browser-rendering/rest-api/markdown-endpoint/
package cloudflare

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "cloudflare"
	defaultBase = "https://api.cloudflare.com"
)

// Client implements ami.Scraper.
type Client struct {
	hc        *httpx.Client
	base      string
	accountID string
}

var _ ami.Scraper = (*Client)(nil)

// Config configures New.
type Config struct {
	AccountID string
	APIToken  string
	// HTTPClient defaults to http.DefaultClient. Use its Transport for retries or rate limits.
	HTTPClient *http.Client
	// BaseURL replaces the API host (for tests and proxies).
	BaseURL string
}

// New returns a client for cfg.AccountID authenticated with cfg.APIToken.
func New(cfg Config) *Client {
	shared := ami.Config{HTTPClient: cfg.HTTPClient, BaseURL: cfg.BaseURL}
	auth := httpx.H("Authorization", "Bearer "+cfg.APIToken)
	return &Client{
		hc:        httpx.New(provider, shared, auth),
		base:      shared.Base(defaultBase),
		accountID: cfg.AccountID,
	}
}

// ScrapeOptions are optional /markdown fields.
type ScrapeOptions struct {
	GotoOptions         *GotoOptions      `json:"gotoOptions,omitempty"`
	WaitForSelector     *WaitForSelector  `json:"waitForSelector,omitempty"`
	RejectResourceTypes []string          `json:"rejectResourceTypes,omitempty"` // image, font, stylesheet, ...
	UserAgent           string            `json:"userAgent,omitempty"`
	SetExtraHTTPHeaders map[string]string `json:"setExtraHTTPHeaders,omitempty"`
	BestAttempt         bool              `json:"bestAttempt,omitempty"` // continue when waits time out
	CacheTTL            *int              `json:"-"`                     // seconds, 0 disables; sent as a query param
}

// GotoOptions control how the page loads before it's converted.
type GotoOptions struct {
	WaitUntil string `json:"waitUntil,omitempty"` // load, domcontentloaded, networkidle0, networkidle2
	Timeout   int    `json:"timeout,omitempty"`   // ms, max 60000
}

// WaitForSelector waits for an element to appear before the page is converted.
type WaitForSelector struct {
	Selector string `json:"selector"`
	Visible  bool   `json:"visible,omitempty"`
	Timeout  int    `json:"timeout,omitempty"` // ms
}

// Scrape returns the page as markdown. Cloudflare may prefix it with YAML frontmatter.
func (c *Client) Scrape(ctx context.Context, req ami.ScrapeRequest) (*ami.Page, error) {
	o, err := httpx.Opts[ScrapeOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	if c.accountID == "" {
		return nil, fmt.Errorf("%s: account ID is required", provider)
	}

	u := c.base + "/client/v4/accounts/" + url.PathEscape(c.accountID) + "/browser-rendering/markdown"
	if o != nil && o.CacheTTL != nil {
		u += "?cacheTTL=" + strconv.Itoa(*o.CacheTTL)
	}

	body := struct {
		URL string `json:"url"`
		*ScrapeOptions
	}{req.URL, o}

	var out struct {
		Success bool   `json:"success"`
		Result  string `json:"result"`
		Meta    struct {
			FinalURL string `json:"finalUrl"`
			Status   int    `json:"status"`
			Title    string `json:"title"`
		} `json:"meta"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}

	raw, err := c.hc.Do(ctx, "POST", u, nil, body, &out)
	if err != nil {
		return nil, err
	}

	if !out.Success {
		reason := "success=false"
		if len(out.Errors) > 0 {
			reason = out.Errors[0].Message
		}

		return nil, httpx.Failed(provider, req.URL, reason)
	}

	if out.Meta.Status >= 400 {
		return nil, httpx.Failed(provider, req.URL, fmt.Sprintf("page returned HTTP %d", out.Meta.Status))
	}

	return &ami.Page{URL: cmp.Or(out.Meta.FinalURL, req.URL), Title: out.Meta.Title, Content: out.Result, Raw: raw}, nil
}
