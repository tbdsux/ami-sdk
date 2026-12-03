package amirouter

import (
	"context"

	ami "github.com/tbdsux/ami-sdk"
)

// Crawl implements ami.Crawler with POST /v1/crawl. To collect a job that
// returned *ami.PendingError, set ResumeID and Options{Provider: its Provider}.
func (c *Client) Crawl(ctx context.Context, req ami.CrawlRequest) (*ami.CrawlResult, error) {
	body := request{URL: req.URL, Limit: req.Limit, ResumeID: req.ResumeID}
	out, raw, err := c.post(ctx, "crawl", body, req.Options)
	if err != nil {
		return nil, err
	}

	return &ami.CrawlResult{ID: out.ID, Pages: out.Pages, Raw: raw}, nil
}
