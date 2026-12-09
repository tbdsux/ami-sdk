package deepseek

import (
	"context"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Answerer = (*Client)(nil)

// AnswerOptions are optional chat completion settings. Web search is always on.
type AnswerOptions struct {
	// Thinking turns on deep thinking search: up to about 20 searches and page reads, slower but more thorough.
	Thinking bool
}

// Answer collects AnswerStream, since DeepSeek's last stream event already holds
// the full answer metadata. Answer.Raw is that event: its server_tool_calls list
// every search DeepSeek ran.
func (c *Client) Answer(ctx context.Context, req ami.AnswerRequest) (*ami.Answer, error) {
	text, citations, raw, err := httpx.Collect(c.AnswerStream(ctx, req))
	if err != nil {
		return nil, err
	}

	return &ami.Answer{Content: text, Citations: citations, Raw: raw}, nil
}
