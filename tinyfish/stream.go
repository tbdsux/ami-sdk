package tinyfish

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"net/url"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.ResearchStreamer = (*Client)(nil)

// ResearchStream starts a research run and streams its events; with ResumeID it
// re-attaches to a run's event stream (events are kept for an hour) and follows
// it to the end. TinyFish's draft text can be revised or discarded mid-run, so
// progress chunks come first and the final report arrives in the last chunk.
func (c *Client) ResearchStream(ctx context.Context, req ami.ResearchRequest) iter.Seq2[ami.Chunk, error] {
	o, err := httpx.Opts[ResearchOptions](provider, req.Options)
	if err != nil {
		return httpx.Fail(err)
	}

	method, u, body := "POST", c.researchBase+"/v1/automation/run-research", any(struct {
		Query string `json:"query"`
		*ResearchOptions
	}{req.Query, o})

	if req.ResumeID != "" {
		method, u, body = "GET", c.researchBase+"/v1/research-run/"+url.PathEscape(req.ResumeID)+"/events", nil
	}

	return httpx.Lazy(func() iter.Seq2[ami.Chunk, error] {
		events := &runEvents{id: req.ResumeID}
		return c.hc.Chunks(ctx, method, u, nil, body, events.parse)
	})
}

// runEvents maps research run events to chunks, remembering the run ID.
type runEvents struct{ id string }

func (r *runEvents) parse(ev httpx.Event) (ami.Chunk, bool, error) {
	var e struct {
		Event             string            `json:"event"`
		ResearchRunID     string            `json:"research_run_id"`
		Result            string            `json:"result"`
		Citations         []json.RawMessage `json:"citations"`
		TerminationReason string            `json:"termination_reason"`
		Message           string            `json:"message"`
	}
	if err := json.Unmarshal(ev.Data, &e); err != nil {
		return ami.Chunk{}, false, fmt.Errorf("%s: decode stream event: %w", provider, err)
	}

	if e.ResearchRunID != "" {
		r.id = e.ResearchRunID
	}

	switch e.Event {
	case "heartbeat", "done":
		return ami.Chunk{}, false, nil
	case "error":
		return ami.Chunk{}, false, httpx.TaskFailed(provider, r.id, "failed", e.Message)
	case "final_result":
		if e.TerminationReason == "synthesis_failed" {
			reason := "synthesis_failed, no report written"
			return ami.Chunk{}, false, httpx.TaskFailed(provider, r.id, "completed", reason)
		}

		ch := ami.Chunk{Text: e.Result, ID: r.id}
		for _, raw := range e.Citations {
			ch.Citations = append(ch.Citations, citation(raw))
		}

		return ch, true, nil
	}

	return ami.Chunk{ID: r.id}, true, nil
}

// citation reads a citation that's either a URL string or a {url, title} object.
func citation(raw json.RawMessage) ami.Citation {
	var u string
	if json.Unmarshal(raw, &u) == nil {
		return ami.Citation{URL: u}
	}

	var c struct {
		URL   string `json:"url"`
		Title string `json:"title"`
	}

	_ = json.Unmarshal(raw, &c)
	return ami.Citation{Title: c.Title, URL: c.URL}
}
