package amirouter

import (
	"context"

	ami "github.com/tbdsux/ami-sdk"
)

// Answer implements ami.Answerer with POST /v1/answer.
func (c *Client) Answer(ctx context.Context, req ami.AnswerRequest) (*ami.Answer, error) {
	out, raw, err := c.post(ctx, "answer", request{Query: req.Query}, req.Options)
	if err != nil {
		return nil, err
	}

	return &ami.Answer{Content: out.Content, Citations: out.Citations, Raw: raw}, nil
}
