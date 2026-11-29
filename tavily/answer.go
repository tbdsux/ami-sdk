package tavily

import (
	"context"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Answerer = (*Client)(nil)

// AnswerOptions configure the search behind the answer. Tavily has no separate
// answer endpoint; Answer calls /search with include_answer, and every search
// result becomes a citation.
type AnswerOptions struct {
	IncludeAnswer string `json:"include_answer,omitempty"` // basic (default here) or advanced
	MaxResults    int    `json:"max_results,omitempty"`    // sources to search, 0-20
	SearchOptions
}

// Answer implements ami.Answerer with POST /search.
func (c *Client) Answer(ctx context.Context, req ami.AnswerRequest) (*ami.Answer, error) {
	o, err := httpx.Opts[AnswerOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		Query string `json:"query"`
		AnswerOptions
	}{Query: req.Query}

	if o != nil {
		body.AnswerOptions = *o
	}

	if body.IncludeAnswer == "" {
		body.IncludeAnswer = "basic"
	}

	var out struct {
		Answer  string `json:"answer"`
		Results []struct {
			Title string `json:"title"`
			URL   string `json:"url"`
		} `json:"results"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/search", nil, body, &out)
	if err != nil {
		return nil, err
	}

	ans := &ami.Answer{Content: out.Answer, Raw: raw}
	for _, r := range out.Results {
		ans.Citations = append(ans.Citations, ami.Citation{Title: r.Title, URL: r.URL})
	}

	return ans, nil
}
