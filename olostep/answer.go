package olostep

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Answerer = (*Client)(nil)

// AnswerOptions are optional /answers fields. Olostep stores answers for 7 days by default.
type AnswerOptions struct {
	// JSONFormat asks for structured output: an object skeleton with empty values,
	// e.g. map[string]string{"author": "", "year": ""}, or a plain-language description.
	JSONFormat any `json:"json_format,omitempty"`
}

// Answer calls /answers, which takes about 3-30 s. Citations are URLs only.
func (c *Client) Answer(ctx context.Context, req ami.AnswerRequest) (*ami.Answer, error) {
	o, err := httpx.Opts[AnswerOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		Task string `json:"task"`
		*AnswerOptions
	}{req.Query, o}

	var out struct {
		Result json.RawMessage `json:"result"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/answers", nil, body, &out)
	if err != nil {
		return nil, err
	}

	// shortcut: docs disagree on whether a free-text answer is result itself (a string)
	// or a field of the result object; accept both until a live call settles it.
	ans := &ami.Answer{Raw: raw}
	var text string
	if json.Unmarshal(out.Result, &text) == nil {
		ans.Content = text
		return ans, nil
	}

	var res struct {
		JSONContent string   `json:"json_content"` // stringified JSON
		TextContent string   `json:"text_content"`
		Answer      string   `json:"answer"`
		Sources     []string `json:"sources"`
	}
	if err := json.Unmarshal(out.Result, &res); err != nil {
		return nil, fmt.Errorf("%s: decode answer result: %w", provider, err)
	}

	ans.Content = cmp.Or(res.JSONContent, res.TextContent, res.Answer)
	for _, u := range res.Sources {
		ans.Citations = append(ans.Citations, ami.Citation{URL: u})
	}

	return ans, nil
}
