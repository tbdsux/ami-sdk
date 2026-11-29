package olostep

import (
	"context"
	"net/url"
	"strconv"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Crawler = (*Client)(nil)

// CrawlOptions are optional /v1/crawls fields. URL patterns are globs, e.g. "/blog/**".
type CrawlOptions struct {
	MaxDepth         int      `json:"max_depth,omitempty"`
	IncludeURLs      []string `json:"include_urls,omitempty"` // default "/**"
	ExcludeURLs      []string `json:"exclude_urls,omitempty"` // wins over IncludeURLs
	IncludeExternal  bool     `json:"include_external,omitempty"`
	IncludeSubdomain bool     `json:"include_subdomain,omitempty"`
	SearchQuery      string   `json:"search_query,omitempty"` // rank pages by relevance
	TopN             int      `json:"top_n,omitempty"`
}

// Crawl starts a crawl job, polls until it ends, lists its pages, then fetches
// each page's markdown. Pages over 6 MB come back with empty Content.
// shortcut: pages are retrieved one at a time; fetch in parallel if large crawls are too slow.
func (c *Client) Crawl(ctx context.Context, req ami.CrawlRequest) (*ami.CrawlResult, error) {
	id, err := c.startCrawl(ctx, req)
	if err != nil {
		return nil, err
	}

	crawlURL := c.base + "/v1/crawls/" + url.PathEscape(id)
	if err := c.waitCrawl(ctx, id, crawlURL); err != nil {
		return nil, err
	}

	return c.collectPages(ctx, id, crawlURL)
}

// startCrawl returns req.ResumeID, or starts a crawl job and returns its ID.
func (c *Client) startCrawl(ctx context.Context, req ami.CrawlRequest) (string, error) {
	o, err := httpx.Opts[CrawlOptions](provider, req.Options)
	if err != nil || req.ResumeID != "" {
		return req.ResumeID, err
	}

	body := struct {
		StartURL string `json:"start_url"`
		MaxPages int    `json:"max_pages"`
		*CrawlOptions
	}{req.URL, httpx.CrawlLimit(req.Limit), o}

	var created struct {
		ID string `json:"id"`
	}
	if _, err := c.hc.Do(ctx, "POST", c.base+"/v1/crawls", nil, body, &created); err != nil {
		return "", err
	}

	if created.ID == "" {
		return "", httpx.TaskFailed(provider, "?", "not started", "no id in response")
	}

	return created.ID, nil
}

// waitCrawl polls the job until it completes.
func (c *Client) waitCrawl(ctx context.Context, id, crawlURL string) error {
	return httpx.Poll(ctx, provider, id, func() (bool, error) {
		var s struct {
			Status string `json:"status"`
		}
		if _, err := c.hc.Do(ctx, "GET", crawlURL, nil, nil, &s); err != nil {
			return false, err
		}

		switch s.Status {
		case "completed":
			return true, nil
		case "failed":
			return false, httpx.TaskFailed(provider, id, s.Status, "")
		}

		return false, nil // in_progress
	})
}

// collectPages lists a finished job's pages, 50 at a time, and fetches each one's markdown.
func (c *Client) collectPages(ctx context.Context, id, crawlURL string) (*ami.CrawlResult, error) {
	res := &ami.CrawlResult{ID: id}
	for cursor := new(int); cursor != nil; {
		var list struct {
			Pages []struct {
				URL        string `json:"url"`
				RetrieveID string `json:"retrieve_id"`
			} `json:"pages"`
			Cursor *int `json:"cursor"` // absent on the last page
		}

		q := url.Values{"cursor": {strconv.Itoa(*cursor)}, "limit": {"50"}}
		raw, err := c.hc.Do(ctx, "GET", crawlURL+"/pages?"+q.Encode(), nil, nil, &list)
		if err != nil {
			return nil, err
		}

		res.Raw = raw
		for _, p := range list.Pages {
			content, err := c.retrieve(ctx, p.RetrieveID)
			if err != nil {
				return nil, err
			}

			res.Pages = append(res.Pages, ami.Page{URL: p.URL, Content: content})
		}

		cursor = list.Cursor
	}

	return res, nil
}

// retrieve fetches one crawled page's markdown.
func (c *Client) retrieve(ctx context.Context, retrieveID string) (string, error) {
	var page struct {
		MarkdownContent string `json:"markdown_content"`
	}

	q := url.Values{"retrieve_id": {retrieveID}, "formats": {"markdown"}}
	_, err := c.hc.Do(ctx, "GET", c.base+"/v1/retrieve?"+q.Encode(), nil, nil, &page)
	return page.MarkdownContent, err
}
