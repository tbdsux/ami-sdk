// Package amirouter is a client for the AMI Router, the HTTP service in this
// repository's router folder. Its Client implements every ami interface, so it
// can stand in for any provider:
//
//	var s ami.Searcher = amirouter.New(ami.Config{APIKey: os.Getenv("AMI_KEY"), BaseURL: "http://127.0.0.1:8090"})
//	res, err := s.Search(ctx, ami.SearchRequest{Query: "go generics", Limit: 5})
//
// Raw holds the router's response body, which names the provider that served
// the call and the ones that failed first ("attempts").
package amirouter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const (
	provider    = "amirouter"
	defaultBase = "http://127.0.0.1:8090"
)

// Client implements ami.Searcher, ami.Scraper, ami.Crawler, ami.Answerer,
// ami.Researcher, ami.AnswerStreamer and ami.ResearchStreamer.
type Client struct {
	hc   *httpx.Client
	base string
}

var (
	_ ami.Searcher         = (*Client)(nil)
	_ ami.Scraper          = (*Client)(nil)
	_ ami.Crawler          = (*Client)(nil)
	_ ami.Answerer         = (*Client)(nil)
	_ ami.Researcher       = (*Client)(nil)
	_ ami.AnswerStreamer   = (*Client)(nil)
	_ ami.ResearchStreamer = (*Client)(nil)
)

// New returns a client authenticated with cfg.APIKey, a key from the router's
// dashboard. cfg.BaseURL is the router's address, http://127.0.0.1:8090 by default.
func New(cfg ami.Config) *Client {
	auth := httpx.H("Authorization", "Bearer "+cfg.APIKey)
	// A trailing slash would make //v1/... paths, which the router redirects as GETs.
	base := strings.TrimRight(cfg.Base(defaultBase), "/")

	return &Client{hc: httpx.New(provider, cfg, auth), base: base}
}

// Options are the fields every router endpoint takes. Pass them as any request's Options.
type Options struct {
	// Provider skips the routing order and uses only this provider. Resuming a
	// job needs the provider that started it: the *ami.PendingError's Provider.
	Provider string `json:"provider"`
	// Raw asks the router to include the provider's original response as "raw" in Raw.
	Raw bool `json:"raw"`
}

// request is the JSON body every router endpoint takes; each reads the fields it needs.
type request struct {
	Query    string `json:"query"`
	URL      string `json:"url"`
	Limit    int    `json:"limit"`
	ResumeID string `json:"resume_id"`
	Stream   bool   `json:"stream"`
	Options
}

// response is every router reply and stream event. The ami types have no JSON
// tags, but encoding/json matches their field names case-insensitively.
type response struct {
	Provider  string
	Pending   bool
	ID        string
	Results   []ami.Result
	Page      ami.Page
	Pages     []ami.Page
	Content   string
	Text      string // stream chunks only
	Citations []ami.Citation
	Error     string
}

// err returns the failure a 2xx reply or stream event reports, or nil.
func (r *response) err() error {
	if r.Pending {
		// The router's long timeout ran out; the job keeps running at the provider.
		return &ami.PendingError{Provider: r.Provider, ID: r.ID, Err: context.DeadlineExceeded}
	}

	if r.Error != "" {
		return fmt.Errorf("%s: %s", provider, r.Error)
	}

	return nil
}

// post sends body to POST /v1/{endpoint}. Non-2xx returns *ami.APIError, whose
// Body lists the failed attempts; 202 returns *ami.PendingError.
func (c *Client) post(
	ctx context.Context, endpoint string, body request, opts any,
) (*response, json.RawMessage, error) {
	o, err := httpx.Opts[Options](provider, opts)
	if err != nil {
		return nil, nil, err
	}

	if o != nil {
		body.Options = *o
	}

	var out response
	raw, err := c.hc.Do(ctx, http.MethodPost, c.base+"/v1/"+endpoint, nil, body, &out)
	if err != nil {
		return nil, nil, err
	}

	return &out, raw, out.err()
}

// Search implements ami.Searcher with POST /v1/search.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	out, raw, err := c.post(ctx, "search", request{Query: req.Query, Limit: req.Limit}, req.Options)
	if err != nil {
		return nil, err
	}

	return &ami.SearchResponse{Results: out.Results, Raw: raw}, nil
}

// Scrape implements ami.Scraper with POST /v1/scrape.
func (c *Client) Scrape(ctx context.Context, req ami.ScrapeRequest) (*ami.Page, error) {
	out, raw, err := c.post(ctx, "scrape", request{URL: req.URL}, req.Options)
	if err != nil {
		return nil, err
	}

	p := out.Page
	p.Raw = raw

	return &p, nil
}

// Providers returns the routing order for each endpoint, from GET /v1/providers.
func (c *Client) Providers(ctx context.Context) (map[string][]string, error) {
	var out map[string][]string
	_, err := c.hc.Do(ctx, http.MethodGet, c.base+"/v1/providers", nil, nil, &out)

	return out, err
}
