package spider

import (
	"context"
	"errors"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Crawler = (*Client)(nil)

// CrawlOptions are optional /crawl fields. Path patterns are regexes.
type CrawlOptions struct {
	Depth         int      `json:"depth,omitempty"`         // default 25
	ReturnFormat  string   `json:"return_format,omitempty"` // markdown (default here), raw, text, ...
	Whitelist     []string `json:"whitelist,omitempty"`
	Blacklist     []string `json:"blacklist,omitempty"`
	Request       string   `json:"request,omitempty"` // smart, http, chrome
	Subdomains    bool     `json:"subdomains,omitempty"`
	TLD           bool     `json:"tld,omitempty"`
	Sitemap       bool     `json:"sitemap,omitempty"`
	RespectRobots *bool    `json:"respect_robots,omitempty"` // default true
}

// Crawl runs a synchronous /crawl. Spider caps a crawl at 2 minutes by
// default. Pages that failed or returned HTTP 400+ are left out.
func (c *Client) Crawl(ctx context.Context, req ami.CrawlRequest) (*ami.CrawlResult, error) {
	o, err := httpx.Opts[CrawlOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	if req.ResumeID != "" {
		return nil, errors.New("spider: crawls are synchronous and can't be resumed")
	}

	body := struct {
		URL   string `json:"url"`
		Limit int    `json:"limit"` // Spider's own default is unlimited
		CrawlOptions
	}{URL: req.URL, Limit: httpx.CrawlLimit(req.Limit)}

	if o != nil {
		body.CrawlOptions = *o
	}

	if body.ReturnFormat == "" {
		body.ReturnFormat = "markdown"
	}

	var out []pageResult
	raw, err := c.hc.Do(ctx, "POST", c.base+"/crawl", nil, body, &out)
	if err != nil {
		return nil, err
	}

	res := &ami.CrawlResult{Raw: raw}
	for _, p := range out {
		if p.Error != "" || p.Status >= 400 {
			continue
		}

		res.Pages = append(res.Pages, ami.Page{URL: p.URL, Content: httpx.Text(p.Content)})
	}

	return res, nil
}
