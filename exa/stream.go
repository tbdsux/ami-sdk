package exa

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var (
	_ ami.AnswerStreamer   = (*Client)(nil)
	_ ami.ResearchStreamer = (*Client)(nil)
)

// AnswerStream streams /answer. Citations arrive in one chunk after the text.
func (c *Client) AnswerStream(ctx context.Context, req ami.AnswerRequest) iter.Seq2[ami.Chunk, error] {
	o, err := httpx.Opts[AnswerOptions](provider, req.Options)
	if err != nil {
		return httpx.Fail(err)
	}

	body := struct {
		Query  string `json:"query"`
		Stream bool   `json:"stream"`
		*AnswerOptions
	}{req.Query, true, o}

	return c.hc.Chunks(ctx, "POST", c.base+"/answer", nil, body, func(ev httpx.Event) (ami.Chunk, bool, error) {
		var d struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Citations []struct {
				URL   string `json:"url"`
				Title string `json:"title"`
			} `json:"citations"`
			Tag     string `json:"tag"`
			Payload struct {
				Error struct {
					Message string `json:"message"`
				} `json:"error"`
			} `json:"payload"`
		}
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			return ami.Chunk{}, false, fmt.Errorf("%s: decode stream event: %w", provider, err)
		}

		if d.Tag == "ERROR" {
			return ami.Chunk{}, false, fmt.Errorf("%s: stream error: %s", provider, d.Payload.Error.Message)
		}

		var ch ami.Chunk
		if len(d.Choices) > 0 {
			ch.Text = d.Choices[0].Delta.Content
		}

		for _, ct := range d.Citations {
			ch.Citations = append(ch.Citations, ami.Citation{Title: ct.Title, URL: ct.URL})
		}

		return ch, true, nil
	})
}

// ResearchStream starts an agent run and streams its events. Exa sends no
// partial report: progress chunks come first, and the whole report arrives in
// the final chunk. Every chunk carries the run ID; if the stream drops, pass it
// to Research as ResumeID.
func (c *Client) ResearchStream(ctx context.Context, req ami.ResearchRequest) iter.Seq2[ami.Chunk, error] {
	if req.ResumeID != "" {
		return httpx.Fail(errors.New("exa: a live run can't be re-attached; use Research with ResumeID"))
	}

	o, err := httpx.Opts[ResearchOptions](provider, req.Options)
	if err != nil {
		return httpx.Fail(err)
	}

	body := struct {
		Query string `json:"query"`
		*ResearchOptions
	}{req.Query, o}

	return httpx.Lazy(func() iter.Seq2[ami.Chunk, error] {
		var events runEvents
		return c.hc.Chunks(ctx, "POST", c.base+"/agent/runs", nil, body, events.parse)
	})
}

// runEvents maps an agent run's events to chunks, remembering the run ID.
type runEvents struct{ id string }

func (r *runEvents) parse(ev httpx.Event) (ami.Chunk, bool, error) {
	var run agentRun
	decodeErr := json.Unmarshal(ev.Data, &run) // tool and source events have other shapes
	if run.ID != "" && decodeErr == nil {
		r.id = run.ID
	}

	switch ev.Name {
	case "agent_run.completed":
		if decodeErr != nil {
			return ami.Chunk{}, false, fmt.Errorf("%s: decode completed run: %w", provider, decodeErr)
		}

		content, citations := run.report()
		return ami.Chunk{Text: content, Citations: citations, ID: r.id}, true, nil
	case "agent_run.failed", "agent_run.cancelled":
		run.ID = r.id
		return ami.Chunk{}, false, run.failure()
	}

	return ami.Chunk{ID: r.id}, true, nil
}
