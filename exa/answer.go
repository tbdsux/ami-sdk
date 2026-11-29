package exa

import (
	"context"
	"encoding/json"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Answerer = (*Client)(nil)

// AnswerOptions are optional /answer fields.
type AnswerOptions struct {
	Model string `json:"model,omitempty"` // exa (default), exa-fast, exa-pro, exa-research
	// Text adds each citation's full page text to the response (read it from Raw).
	Text bool `json:"text,omitempty"`
	// OutputSchema is a JSON schema; Answer.Content becomes the matching JSON.
	OutputSchema any    `json:"outputSchema,omitempty"`
	SystemPrompt string `json:"systemPrompt,omitempty"`
	UserLocation string `json:"userLocation,omitempty"`
}

// Answer implements ami.Answerer with POST /answer.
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
		Answer    json.RawMessage `json:"answer"` // a string, or an object with OutputSchema
		Citations []struct {
			URL   string `json:"url"`
			Title string `json:"title"`
		} `json:"citations"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/answer", nil, body, &out)
	if err != nil {
		return nil, err
	}

	ans := &ami.Answer{Content: httpx.Text(out.Answer), Raw: raw}
	for _, ct := range out.Citations {
		ans.Citations = append(ans.Citations, ami.Citation{Title: ct.Title, URL: ct.URL})
	}

	return ans, nil
}
