package firecrawl

import (
	"cmp"
	"context"
	"net/url"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Crawler = (*Client)(nil)

// CrawlOptions are optional /v2/crawl fields. Path patterns are regexes
// matched against the URL path.
type CrawlOptions struct {
	MaxDiscoveryDepth int `json:"maxDiscoveryDepth,omitempty"`
	// IncludePaths must match the start URL too, or nothing is crawled.
	IncludePaths       []string       `json:"includePaths,omitempty"`
	ExcludePaths       []string       `json:"excludePaths,omitempty"`
	Sitemap            string         `json:"sitemap,omitempty"` // skip, include (default), only
	CrawlEntireDomain  bool           `json:"crawlEntireDomain,omitempty"`
	AllowExternalLinks bool           `json:"allowExternalLinks,omitempty"`
	AllowSubdomains    bool           `json:"allowSubdomains,omitempty"`
	ScrapeOptions      *ScrapeOptions `json:"scrapeOptions,omitempty"` // per-page format and filters
}

// Crawl starts a crawl job, polls until it ends, then reads every page of
// results. Pages that failed or returned HTTP 400+ are left out. Results are
// kept for 24 hours, so a ResumeID older than that won't work.
func (c *Client) Crawl(ctx context.Context, req ami.CrawlRequest) (*ami.CrawlResult, error) {
	id, err := c.startCrawl(ctx, req)
	if err != nil {
		return nil, err
	}

	jobURL := c.base + "/v2/crawl/" + url.PathEscape(id)
	if err := c.waitCrawl(ctx, id, jobURL); err != nil {
		return nil, err
	}

	return c.collectPages(ctx, id, jobURL)
}

// startCrawl returns req.ResumeID, or starts a crawl job and returns its ID.
func (c *Client) startCrawl(ctx context.Context, req ami.CrawlRequest) (string, error) {
	o, err := httpx.Opts[CrawlOptions](provider, req.Options)
	if err != nil || req.ResumeID != "" {
		return req.ResumeID, err
	}

	body := struct {
		URL   string `json:"url"`
		Limit int    `json:"limit"`
		*CrawlOptions
	}{req.URL, httpx.CrawlLimit(req.Limit), o}

	var created struct {
		ID string `json:"id"`
	}
	if _, err := c.hc.Do(ctx, "POST", c.base+"/v2/crawl", nil, body, &created); err != nil {
		return "", err
	}

	if created.ID == "" {
		return "", httpx.TaskFailed(provider, "?", "not started", "no id in response")
	}

	return created.ID, nil
}

// waitCrawl polls the job until it completes.
func (c *Client) waitCrawl(ctx context.Context, id, jobURL string) error {
	return httpx.Poll(ctx, provider, id, func() (bool, error) {
		var s struct {
			Status string `json:"status"`
		}
		if _, err := c.hc.Do(ctx, "GET", jobURL, nil, nil, &s); err != nil {
			return false, err
		}

		switch s.Status {
		case "completed":
			return true, nil
		case "failed", "cancelled":
			return false, httpx.TaskFailed(provider, id, s.Status, "")
		}

		return false, nil // scraping
	})
}

// collectPages reads a finished job's results. They come in chunks of up to
// 10 MB, so it follows next while that still returns data.
func (c *Client) collectPages(ctx context.Context, id, jobURL string) (*ami.CrawlResult, error) {
	res := &ami.CrawlResult{ID: id}
	for u := jobURL; u != ""; {
		var page struct {
			Next string `json:"next"`
			Data []struct {
				Markdown string `json:"markdown"`
				HTML     string `json:"html"`
				Metadata struct {
					Title      string `json:"title"`
					URL        string `json:"url"`
					SourceURL  string `json:"sourceURL"`
					StatusCode int    `json:"statusCode"`
					Error      string `json:"error"`
				} `json:"metadata"`
			} `json:"data"`
		}

		raw, err := c.hc.Do(ctx, "GET", u, nil, nil, &page)
		if err != nil {
			return nil, err
		}

		res.Raw = raw
		for _, d := range page.Data {
			m := d.Metadata
			if m.Error != "" || m.StatusCode >= 400 {
				continue
			}

			res.Pages = append(res.Pages, ami.Page{
				URL:     cmp.Or(m.URL, m.SourceURL),
				Title:   m.Title,
				Content: cmp.Or(d.Markdown, d.HTML),
			})
		}

		u = ""
		if page.Next != "" && len(page.Data) > 0 {
			u = httpx.Rebase(c.base, page.Next)
		}
	}

	return res, nil
}
