package linkup

import (
	"context"
	"encoding/json"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Answerer = (*Client)(nil)

// AnswerOptions configure the search behind the answer (Depth defaults to standard).
type AnswerOptions struct {
	SearchOptions
	// StructuredOutputSchema is a JSON schema string with an object root. Setting it
	// makes Answer.Content the JSON object instead of a written answer.
	StructuredOutputSchema string `json:"structuredOutputSchema,omitempty"`
	IncludeInlineCitations bool   `json:"includeInlineCitations,omitempty"`
}

type source struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Answer calls /search with outputType sourcedAnswer, or structured when a schema is set.
func (c *Client) Answer(ctx context.Context, req ami.AnswerRequest) (*ami.Answer, error) {
	o, err := httpx.Opts[AnswerOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	body := struct {
		Q              string `json:"q"`
		OutputType     string `json:"outputType"`
		IncludeSources bool   `json:"includeSources,omitempty"`
		AnswerOptions
	}{Q: req.Query, OutputType: "sourcedAnswer"}

	if o != nil {
		body.AnswerOptions = *o
	}

	if body.Depth == "" {
		body.Depth = "standard"
	}

	structured := body.StructuredOutputSchema != ""
	if structured {
		body.OutputType, body.IncludeSources = "structured", true
	}

	var out struct {
		Answer  string          `json:"answer"`
		Data    json.RawMessage `json:"data"` // structured output, when includeSources wraps it
		Sources []source        `json:"sources"`
	}

	raw, err := c.hc.Do(ctx, "POST", c.base+"/v1/search", nil, body, &out)
	if err != nil {
		return nil, err
	}

	ans := &ami.Answer{Content: out.Answer, Raw: raw}
	if structured {
		ans.Content = string(out.Data)
	}

	for _, s := range out.Sources {
		ans.Citations = append(ans.Citations, ami.Citation{Title: s.Name, URL: s.URL})
	}

	return ans, nil
}
