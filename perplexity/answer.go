package perplexity

import (
	"context"
	"fmt"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Answerer = (*Client)(nil)

// AnswerOptions are optional Agent API fields for a quick answer. Without
// Effort or Model, Effort is "fast", which replaces the retired sonar models.
type AnswerOptions struct {
	Effort             string `json:"effort,omitempty"` // fast, low, medium, high
	Model              string `json:"model,omitempty"`  // provider/model; adds the web_search tool
	Instructions       string `json:"instructions,omitempty"`
	LanguagePreference string `json:"language_preference,omitempty"` // ISO 639-1
	// ResponseFormat requests structured output:
	// {"type":"json_schema","json_schema":{"name":"...","schema":{...}}}.
	ResponseFormat any `json:"response_format,omitempty"`
}

// Answer makes a synchronous Agent API call.
func (c *Client) Answer(ctx context.Context, req ami.AnswerRequest) (*ami.Answer, error) {
	o, err := httpx.Opts[AnswerOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	var out agentResponse
	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/agent", nil, answerBody(req.Query, o, false), &out)
	if err != nil {
		return nil, err
	}

	if out.Status != "completed" {
		return nil, fmt.Errorf("%s: answer %s: %s", provider, out.Status, out.errorMessage())
	}

	content, citations := out.parse()
	return &ami.Answer{Content: content, Citations: citations, Raw: raw}, nil
}

func answerBody(query string, o *AnswerOptions, stream bool) any {
	body := struct {
		Input  string           `json:"input"`
		Stream bool             `json:"stream,omitempty"`
		Tools  []map[string]any `json:"tools,omitempty"`
		AnswerOptions
	}{Input: query, Stream: stream}

	if o != nil {
		body.AnswerOptions = *o
	}

	switch {
	case body.Effort == "" && body.Model == "":
		body.Effort = "fast"
	case body.Effort == "":
		// Effort presets include web search; a bare model doesn't, and would answer without sources.
		body.Tools = []map[string]any{{"type": "web_search"}}
	}

	return body
}
