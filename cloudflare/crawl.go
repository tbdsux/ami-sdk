package cloudflare

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"strings"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Crawler = (*Client)(nil)

// CrawlOptions are optional /crawl fields.
type CrawlOptions struct {
	Depth  int         `json:"depth,omitempty"`
	Source string      `json:"source,omitempty"` // all (default), sitemaps, links
	Render *bool       `json:"render,omitempty"` // default true; false fetches without running JavaScript
	MaxAge *int        `json:"maxAge,omitempty"` // seconds of cache tolerance, default 86400
	Scope  *CrawlScope `json:"options,omitempty"`
}

// CrawlScope limits which links are followed. Patterns are wildcards: * stays
// within one path segment, ** crosses segments, and excludes win.
type CrawlScope struct {
	IncludePatterns      []string `json:"includePatterns,omitempty"`
	ExcludePatterns      []string `json:"excludePatterns,omitempty"`
	IncludeExternalLinks bool     `json:"includeExternalLinks,omitempty"`
	IncludeSubdomains    bool     `json:"includeSubdomains,omitempty"`
}

// Crawl starts a crawl job, polls until it ends, then reads every completed
// page. Results are kept for 14 days.
func (c *Client) Crawl(ctx context.Context, req ami.CrawlRequest) (*ami.CrawlResult, error) {
	if c.accountID == "" {
		return nil, fmt.Errorf("%s: account ID is required", provider)
	}

	// Crawling lives under the product's new name; scraping still uses /browser-rendering/.
	base := c.base + "/client/v4/accounts/" + url.PathEscape(c.accountID) + "/browser-run/crawl"
	id, err := c.startCrawl(ctx, req, base)
	if err != nil {
		return nil, err
	}

	jobURL := base + "/" + url.PathEscape(id)
	if err := c.waitCrawl(ctx, id, jobURL); err != nil {
		return nil, err
	}

	return c.collectPages(ctx, id, jobURL)
}

// startCrawl returns req.ResumeID, or starts a crawl job and returns its ID.
func (c *Client) startCrawl(ctx context.Context, req ami.CrawlRequest, base string) (string, error) {
	o, err := httpx.Opts[CrawlOptions](provider, req.Options)
	if err != nil || req.ResumeID != "" {
		return req.ResumeID, err
	}

	body := struct {
		URL     string   `json:"url"`
		Limit   int      `json:"limit"`
		Formats []string `json:"formats"` // Cloudflare defaults to HTML
		*CrawlOptions
	}{req.URL, httpx.CrawlLimit(req.Limit), []string{"markdown"}, o}

	var created struct {
		Result string `json:"result"` // the job ID
	}
	if _, err := c.hc.Do(ctx, "POST", base, nil, body, &created); err != nil {
		return "", err
	}

	if created.Result == "" {
		return "", httpx.TaskFailed(provider, "?", "not started", "no job id in response")
	}

	return created.Result, nil
}

// waitCrawl polls the job until it completes.
func (c *Client) waitCrawl(ctx context.Context, id, jobURL string) error {
	return httpx.Poll(ctx, provider, id, func() (bool, error) {
		var s struct {
			Result struct {
				Status string `json:"status"`
			} `json:"result"`
		}
		if _, err := c.hc.Do(ctx, "GET", jobURL+"?limit=1", nil, nil, &s); err != nil {
			return false, err
		}

		switch st := s.Result.Status; {
		case st == "completed":
			return true, nil
		case st == "errored" || strings.HasPrefix(st, "cancelled"):
			return false, httpx.TaskFailed(provider, id, st, "")
		}

		return false, nil // running
	})
}

// collectPages reads a finished job's completed records, page by page.
func (c *Client) collectPages(ctx context.Context, id, jobURL string) (*ami.CrawlResult, error) {
	res := &ami.CrawlResult{ID: id}
	for cursor, first := "", true; first || cursor != ""; first = false {
		q := url.Values{"status": {"completed"}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}

		var page struct {
			Result struct {
				Records []struct {
					URL      string `json:"url"`
					Markdown string `json:"markdown"`
					Metadata struct {
						Title string `json:"title"`
						URL   string `json:"url"`
					} `json:"metadata"`
				} `json:"records"`
				Cursor string `json:"cursor"`
			} `json:"result"`
		}

		raw, err := c.hc.Do(ctx, "GET", jobURL+"?"+q.Encode(), nil, nil, &page)
		if err != nil {
			return nil, err
		}

		res.Raw = raw
		for _, r := range page.Result.Records {
			res.Pages = append(res.Pages, ami.Page{
				URL:     cmp.Or(r.Metadata.URL, r.URL),
				Title:   r.Metadata.Title,
				Content: r.Markdown,
			})
		}

		cursor = page.Result.Cursor
	}

	return res, nil
}
