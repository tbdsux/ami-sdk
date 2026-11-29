package tavily

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.ResearchStreamer = (*Client)(nil)

// ResearchStream streams a research task: tool-call progress first, then the
// report text, then the sources. Tavily puts no task ID in the stream, so a
// dropped stream can't be resumed.
func (c *Client) ResearchStream(ctx context.Context, req ami.ResearchRequest) iter.Seq2[ami.Chunk, error] {
	if req.ResumeID != "" {
		return httpx.Fail(errors.New("tavily: use Research with ResumeID to collect a task that was already started"))
	}

	o, err := httpx.Opts[ResearchOptions](provider, req.Options)
	if err != nil {
		return httpx.Fail(err)
	}

	body := struct {
		Input  string `json:"input"`
		Stream bool   `json:"stream"`
		*ResearchOptions
	}{req.Query, true, o}

	return c.hc.Chunks(ctx, "POST", c.base+"/research", nil, body, func(ev httpx.Event) (ami.Chunk, bool, error) {
		var e struct {
			Object  string `json:"object"`
			Error   string `json:"error"`
			Choices []struct {
				Delta struct {
					Content json.RawMessage `json:"content"` // a string, or an object with OutputSchema
					Sources []struct {
						Title string `json:"title"`
						URL   string `json:"url"`
					} `json:"sources"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(ev.Data, &e); err != nil {
			return ami.Chunk{}, false, fmt.Errorf("%s: decode stream event: %w", provider, err)
		}

		if e.Object == "error" {
			return ami.Chunk{}, false, fmt.Errorf("%s: research stream: %s", provider, e.Error)
		}

		var ch ami.Chunk
		if len(e.Choices) > 0 {
			d := e.Choices[0].Delta
			ch.Text = httpx.Text(d.Content)
			for _, s := range d.Sources {
				ch.Citations = append(ch.Citations, ami.Citation{Title: s.Title, URL: s.URL})
			}
		}

		return ch, true, nil // tool_calls deltas are progress
	})
}
