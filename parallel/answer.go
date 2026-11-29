package parallel

import (
	"context"
	"fmt"
	"strings"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Answerer = (*Client)(nil)

// AnswerOptions are optional Responses API fields. Web search is always on.
type AnswerOptions struct {
	Effort       string // low (~5-10 s), medium (default, ~15-20 s), high (~30-60 s), auto
	Instructions string
	// TextFormat requests structured output: {"type":"json_schema","name":"...","schema":{...}}.
	// The schema needs an object root, every property in required, and additionalProperties false.
	TextFormat     any
	AllowedDomains []string
	BlockedDomains []string
}

// Answer makes a synchronous Responses API call.
func (c *Client) Answer(ctx context.Context, req ami.AnswerRequest) (*ami.Answer, error) {
	o, err := httpx.Opts[AnswerOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := answerBody(req.Query, o)
	var out struct {
		Status string `json:"status"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
		Output []struct {
			Type    string `json:"type"`
			Content []struct {
				Type        string `json:"type"`
				Text        string `json:"text"`
				Annotations []struct {
					URL   string `json:"url"`
					Title string `json:"title"`
				} `json:"annotations"`
			} `json:"content"`
		} `json:"output"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/responses", nil, body, &out)
	if err != nil {
		return nil, err
	}

	if out.Status == "failed" {
		reason := ""
		if out.Error != nil {
			reason = out.Error.Message
		}

		return nil, fmt.Errorf("%s: answer failed: %s", provider, reason)
	}

	ans := &ami.Answer{Raw: raw}
	var text []string
	for _, item := range out.Output {
		for _, part := range item.Content {
			if item.Type != "message" || part.Type != "output_text" {
				continue
			}

			text = append(text, part.Text)

			for _, a := range part.Annotations {
				ans.Citations = append(ans.Citations, ami.Citation{Title: a.Title, URL: a.URL})
			}
		}
	}

	ans.Content = strings.Join(text, "\n")
	ans.Citations = httpx.Dedupe(ans.Citations)
	return ans, nil
}

func answerBody(query string, o *AnswerOptions) map[string]any {
	body := map[string]any{"model": "parallel", "input": query}
	if o == nil {
		return body
	}

	if o.Effort != "" {
		body["reasoning"] = map[string]string{"effort": o.Effort}
	}

	if o.Instructions != "" {
		body["instructions"] = o.Instructions
	}

	if o.TextFormat != nil {
		body["text"] = map[string]any{"format": o.TextFormat}
	}

	if len(o.AllowedDomains)+len(o.BlockedDomains) > 0 {
		filters := map[string][]string{}
		if len(o.AllowedDomains) > 0 {
			filters["allowed_domains"] = o.AllowedDomains
		}

		if len(o.BlockedDomains) > 0 {
			filters["blocked_domains"] = o.BlockedDomains
		}

		body["tools"] = []map[string]any{{"type": "web_search", "filters": filters}}
	}

	return body
}
