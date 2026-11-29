package parallel

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.AnswerStreamer = (*Client)(nil)

// AnswerStream streams a Responses API answer. Parallel currently sends the
// whole answer as one delta, then one chunk per citation.
func (c *Client) AnswerStream(ctx context.Context, req ami.AnswerRequest) iter.Seq2[ami.Chunk, error] {
	o, err := httpx.Opts[AnswerOptions](provider, req.Options)
	if err != nil {
		return httpx.Fail(err)
	}

	body := answerBody(req.Query, o)
	body["stream"] = true
	return c.hc.Chunks(ctx, "POST", c.base+"/v1/responses", nil, body, func(ev httpx.Event) (ami.Chunk, bool, error) {
		var e struct {
			Type       string `json:"type"`
			Delta      string `json:"delta"`
			Message    string `json:"message"` // on error events
			Annotation *struct {
				URL   string `json:"url"`
				Title string `json:"title"`
			} `json:"annotation"`
			Response *struct {
				Error *struct {
					Message string `json:"message"`
				} `json:"error"`
			} `json:"response"`
		}
		if err := json.Unmarshal(ev.Data, &e); err != nil {
			return ami.Chunk{}, false, fmt.Errorf("%s: decode stream event: %w", provider, err)
		}

		switch e.Type {
		case "response.output_text.delta":
			return ami.Chunk{Text: e.Delta}, true, nil
		case "response.output_text.annotation.added":
			if e.Annotation != nil {
				citation := ami.Citation{Title: e.Annotation.Title, URL: e.Annotation.URL}
				return ami.Chunk{Citations: []ami.Citation{citation}}, true, nil
			}
		case "response.failed", "error":
			reason := e.Message
			if e.Response != nil && e.Response.Error != nil {
				reason = e.Response.Error.Message
			}

			return ami.Chunk{}, false, fmt.Errorf("%s: answer failed: %s", provider, reason)
		}

		return ami.Chunk{}, true, nil // progress: web searches, output items, completion
	})
}
