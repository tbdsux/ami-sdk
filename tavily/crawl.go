package tavily

import (
	"context"
	"errors"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Crawler = (*Client)(nil)

// CrawlOptions are optional /crawl fields. Path and domain patterns are regexes.
type CrawlOptions struct {
	MaxDepth       int      `json:"max_depth,omitempty"`   // 1-5, default 1
	MaxBreadth     int      `json:"max_breadth,omitempty"` // links followed per page, default 20
	SelectPaths    []string `json:"select_paths,omitempty"`
	ExcludePaths   []string `json:"exclude_paths,omitempty"`
	SelectDomains  []string `json:"select_domains,omitempty"`
	ExcludeDomains []string `json:"exclude_domains,omitempty"`
	AllowExternal  *bool    `json:"allow_external,omitempty"` // default true
	Format         string   `json:"format,omitempty"`         // markdown (default) or text
	ExtractDepth   string   `json:"extract_depth,omitempty"`  // basic or advanced
	Instructions   string   `json:"instructions,omitempty"`   // natural-language focus; billed differently
	Timeout        float64  `json:"timeout,omitempty"`        // seconds, 10-150 (default 150)
}

// Crawl runs a synchronous /crawl, which can take up to 150 s. Tavily returns
// no page titles, and pages that failed are simply absent.
func (c *Client) Crawl(ctx context.Context, req ami.CrawlRequest) (*ami.CrawlResult, error) {
	o, err := httpx.Opts[CrawlOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	if req.ResumeID != "" {
		return nil, errors.New("tavily: crawls are synchronous and can't be resumed")
	}

	body := struct {
		URL   string `json:"url"`
		Limit int    `json:"limit"`
		*CrawlOptions
	}{req.URL, httpx.CrawlLimit(req.Limit), o}

	var out struct {
		Results []struct {
			URL        string `json:"url"`
			RawContent string `json:"raw_content"`
		} `json:"results"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/crawl", nil, body, &out)
	if err != nil {
		return nil, err
	}

	res := &ami.CrawlResult{Raw: raw}
	for _, r := range out.Results {
		res.Pages = append(res.Pages, ami.Page{URL: r.URL, Content: r.RawContent})
	}

	return res, nil
}
