package brave

import (
	"context"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

// Brave's AI Grounding endpoint (model "brave") only returns citations when
// streaming, so Answer collects AnswerStream.
var _ ami.Answerer = (*Client)(nil)

// AnswerOptions are optional AI Grounding fields. Answers need the Answers plan.
type AnswerOptions struct {
	Country  string `json:"country,omitempty"` // default us
	Language string `json:"language,omitempty"`
}

// Answer collects AnswerStream. Answer.Raw is the last stream event.
func (c *Client) Answer(ctx context.Context, req ami.AnswerRequest) (*ami.Answer, error) {
	text, citations, raw, err := httpx.Collect(c.AnswerStream(ctx, req))
	if err != nil {
		return nil, err
	}

	return &ami.Answer{Content: text, Citations: citations, Raw: raw}, nil
}
