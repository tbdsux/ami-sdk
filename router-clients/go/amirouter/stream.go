package amirouter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"iter"
	"net/http"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

// AnswerStream implements ami.AnswerStreamer with POST /v1/answer and "stream": true.
func (c *Client) AnswerStream(ctx context.Context, req ami.AnswerRequest) iter.Seq2[ami.Chunk, error] {
	return c.stream(ctx, "answer", request{Query: req.Query, Stream: true}, req.Options)
}

// ResearchStream implements ami.ResearchStreamer with POST /v1/research and "stream": true.
func (c *Client) ResearchStream(ctx context.Context, req ami.ResearchRequest) iter.Seq2[ami.Chunk, error] {
	body := request{Query: req.Query, ResumeID: req.ResumeID, Stream: true}
	return c.stream(ctx, "research", body, req.Options)
}

// stream yields the router's events as chunks. Chunk.Raw is the event's JSON.
func (c *Client) stream(ctx context.Context, endpoint string, body request, opts any) iter.Seq2[ami.Chunk, error] {
	return func(yield func(ami.Chunk, error) bool) {
		o, err := httpx.Opts[Options](provider, opts)
		if err != nil {
			yield(ami.Chunk{}, err)
			return
		}

		if o != nil {
			body.Options = *o
		}

		for ev, err := range c.hc.Stream(ctx, http.MethodPost, c.base+"/v1/"+endpoint, nil, body) {
			if !emit(yield, ev, err) {
				return
			}
		}

		// The router ends every stream it finishes with the done event.
		yield(ami.Chunk{}, fmt.Errorf("%s: stream ended before the done event: %w", provider, io.ErrUnexpectedEOF))
	}
}

// emit yields one event and reports whether to read on. The "done" event ends
// the stream, with an error if it failed partway. A job still pending before
// the first chunk comes back as plain JSON, which httpx reads as one event.
func emit(yield func(ami.Chunk, error) bool, ev httpx.Event, err error) bool {
	if err != nil {
		yield(ami.Chunk{}, err)
		return false
	}

	var out response
	if err := json.Unmarshal(ev.Data, &out); err != nil {
		yield(ami.Chunk{}, fmt.Errorf("%s: decode stream event: %w", provider, err))
		return false
	}

	if err := out.err(); err != nil {
		yield(ami.Chunk{}, err)
		return false
	}

	if ev.Name == "done" {
		return false
	}

	return yield(ami.Chunk{Text: out.Text, Citations: out.Citations, ID: out.ID, Raw: ev.Data}, nil)
}
