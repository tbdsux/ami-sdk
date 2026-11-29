package youcom

import (
	"context"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Answerer = (*Client)(nil)

// AnswerOptions are optional /v1/answer fields. The API rejects unknown fields
// and has no structured output; use Research for JSON.
type AnswerOptions struct {
	Freshness      string   `json:"freshness,omitempty"` // day, week, month, year, or YYYY-MM-DDtoYYYY-MM-DD
	Country        string   `json:"country,omitempty"`
	Language       string   `json:"language,omitempty"`
	SafeSearch     string   `json:"safesearch,omitempty"`      // off, moderate (default), strict
	IncludeDomains []string `json:"include_domains,omitempty"` // not combinable with the other two
	ExcludeDomains []string `json:"exclude_domains,omitempty"`
	BoostDomains   []string `json:"boost_domains,omitempty"`
}

// Answer calls /v1/answer on api.you.com. Query is limited to 400 characters.
func (c *Client) Answer(ctx context.Context, req ami.AnswerRequest) (*ami.Answer, error) {
	o, err := httpx.Opts[AnswerOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		Query string `json:"query"`
		*AnswerOptions
	}{req.Query, o}

	var out struct {
		Answer    string `json:"answer"`
		Citations []struct {
			Source string `json:"source"` // the cited URL
		} `json:"citations"`
		Results struct {
			Web []struct {
				URL   string `json:"url"`
				Title string `json:"title"`
			} `json:"web"`
		} `json:"results"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.researchBase+"/v1/answer", nil, body, &out)
	if err != nil {
		return nil, err
	}

	// Citations carry no title; borrow it from the matching search result.
	titles := map[string]string{}
	for _, w := range out.Results.Web {
		titles[w.URL] = w.Title
	}

	ans := &ami.Answer{Content: out.Answer, Raw: raw}
	for _, ct := range out.Citations {
		ans.Citations = append(ans.Citations, ami.Citation{Title: titles[ct.Source], URL: ct.Source})
	}

	return ans, nil
}
