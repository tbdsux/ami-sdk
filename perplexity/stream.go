package perplexity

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

// AnswerStream streams an Agent API answer.
func (c *Client) AnswerStream(ctx context.Context, req ami.AnswerRequest) iter.Seq2[ami.Chunk, error] {
	o, err := httpx.Opts[AnswerOptions](provider, req.Options)
	if err != nil {
		return httpx.Fail(err)
	}

	return c.streamAgent(ctx, answerBody(req.Query, o, true))
}

// ResearchStream streams a background Agent API run. Every chunk after the
// first carries the run ID; if the stream drops, pass it to Research as ResumeID.
func (c *Client) ResearchStream(ctx context.Context, req ami.ResearchRequest) iter.Seq2[ami.Chunk, error] {
	if req.ResumeID != "" {
		return httpx.Fail(errors.New("perplexity: use Research with ResumeID to collect a started run"))
	}

	o, err := httpx.Opts[ResearchOptions](provider, req.Options)
	if err != nil {
		return httpx.Fail(err)
	}

	return c.streamAgent(ctx, researchBody(req.Query, o, true))
}

// streamAgent maps Agent API stream events to chunks. Text comes from
// output_text deltas; sources come from each search_results event.
func (c *Client) streamAgent(ctx context.Context, body any) iter.Seq2[ami.Chunk, error] {
	return httpx.Lazy(func() iter.Seq2[ami.Chunk, error] {
		var events agentEvents
		return c.hc.Chunks(ctx, "POST", c.base+"/v1/agent", nil, body, events.parse)
	})
}

// agentEvents maps Agent API stream events to chunks. It remembers the run ID
// and whether any text deltas arrived.
type agentEvents struct {
	id      string
	sawText bool
}

func (a *agentEvents) parse(ev httpx.Event) (ami.Chunk, bool, error) {
	var e struct {
		Type     string         `json:"type"`
		Delta    string         `json:"delta"`
		Response *agentResponse `json:"response"`
		Results  []struct {
			Title string `json:"title"`
			URL   string `json:"url"`
		} `json:"results"`
	}
	if err := json.Unmarshal(ev.Data, &e); err != nil {
		return ami.Chunk{}, false, fmt.Errorf("%s: decode stream event: %w", provider, err)
	}

	if e.Response != nil && e.Response.ID != "" {
		a.id = e.Response.ID
	}

	ch := ami.Chunk{ID: a.id}
	switch e.Type {
	case "response.output_text.delta":
		ch.Text, a.sawText = e.Delta, true
	case "response.reasoning.search_results":
		for _, r := range e.Results {
			ch.Citations = append(ch.Citations, ami.Citation{Title: r.Title, URL: r.URL})
		}
	case "response.completed":
		if e.Response == nil {
			break
		}

		text, citations := e.Response.parse()
		ch.Citations = citations
		if !a.sawText { // some presets send no deltas, only the finished text
			ch.Text = text
		}
	case "response.failed":
		reason := ""
		if e.Response != nil {
			reason = e.Response.errorMessage()
		}

		return ami.Chunk{}, false, fmt.Errorf("%s: run %s failed: %s", provider, a.id, reason)
	}

	return ch, true, nil
}
