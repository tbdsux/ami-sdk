// Package deepseek is a client for DeepSeek's Search and Fetch APIs, and for
// answers from its chat API with the built-in web search tool.
// Docs: https://api-docs.deepseek.com/guides/search/ and https://api-docs.deepseek.com/guides/web_tools/
package deepseek

import (
	"context"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

const provider = "deepseek"

// Client implements ami.Searcher, ami.Scraper, ami.Answerer and ami.AnswerStreamer.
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
	return &Client{
		hc:   httpx.New(provider, cfg, httpx.H("Authorization", "Bearer "+cfg.APIKey)),
		base: cfg.Base("https://api.deepseek.com"),
	}
}

// SearchOptions are optional /v1/tools/search fields. SearchRequest.Limit maxes out at 50.
// Search operators (site:, -site:, lang:, after:, before:) go in the query itself.
type SearchOptions struct {
	OriQuestion  string `json:"ori_question,omitempty"` // the user's original question, when Query is a rewrite of it
	Localization string `json:"localization,omitempty"` // an IP address to localize results for
	NeedContent  bool   `json:"need_content,omitempty"` // fills Result.Content with the page text
}

// Search implements ami.Searcher with POST /v1/tools/search.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
	o, err := httpx.Opts[SearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		Query string `json:"query"`
		Count int    `json:"count,omitempty"`
		*SearchOptions
	}{req.Query, req.Limit, o}

	var out struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Snippet string `json:"snippet"`
			Content string `json:"content"`
		} `json:"results"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/tools/search", nil, body, &out)
	if err != nil {
		return nil, err
	}

	res := &ami.SearchResponse{Raw: raw}
	for _, r := range out.Results {
		res.Results = append(res.Results, ami.Result{
			Title:   r.Title,
			URL:     r.URL,
			Snippet: r.Snippet,
			Content: r.Content,
		})
	}

	return res, nil
}

// Scrape implements ami.Scraper with POST /v1/tools/fetch. It takes no Options.
func (c *Client) Scrape(ctx context.Context, req ami.ScrapeRequest) (*ami.Page, error) {
	body := struct {
		URL string `json:"url"`
	}{req.URL}

	var out struct {
		Title   string `json:"title"`
		Content string `json:"content"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/tools/fetch", nil, body, &out)
	if err != nil {
		return nil, err
	}

	return &ami.Page{URL: req.URL, Title: out.Title, Content: out.Content, Raw: raw}, nil
}
