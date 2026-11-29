package exa

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Researcher = (*Client)(nil)

// ResearchOptions are optional Agent API fields. Exa's older /research
// endpoints were removed; the Agent API replaces them.
type ResearchOptions struct {
	// Effort is minimal, low, medium, high, xhigh (fixed price per run), or
	// auto (default) and ultra (metered, capped at $5 and $20 unless Budget says otherwise).
	Effort       string `json:"effort,omitempty"`
	SystemPrompt string `json:"systemPrompt,omitempty"`
	// OutputSchema is a JSON schema; Report.Content becomes the matching JSON.
	OutputSchema any     `json:"outputSchema,omitempty"`
	Budget       *Budget `json:"budget,omitempty"`
}

// Budget caps an agent run's cost and, for ultra, its duration.
type Budget struct {
	MaxCostDollars     float64 `json:"maxCostDollars,omitempty"`     // 1-100
	MaxDurationSeconds int     `json:"maxDurationSeconds,omitempty"` // 300-10800, ultra only
}

// Research starts an agent run and polls until it finishes.
func (c *Client) Research(ctx context.Context, req ami.ResearchRequest) (*ami.Report, error) {
	o, err := httpx.Opts[ResearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	id := req.ResumeID
	if id == "" {
		body := struct {
			Query string `json:"query"`
			*ResearchOptions
		}{req.Query, o}

		var created struct {
			ID string `json:"id"`
		}
		if _, err := c.hc.Do(ctx, "POST", c.base+"/agent/runs", nil, body, &created); err != nil {
			return nil, err
		}

		if created.ID == "" {
			return nil, httpx.TaskFailed(provider, "?", "not started", "no id in response")
		}

		id = created.ID
	}

	var out agentRun
	var raw json.RawMessage
	err = httpx.Poll(ctx, provider, id, func() (bool, error) {
		r, err := c.hc.Do(ctx, "GET", c.base+"/agent/runs/"+url.PathEscape(id), nil, nil, &out)
		raw = r
		if err != nil {
			return false, err
		}

		switch out.Status {
		case "completed":
			return true, nil
		case "failed", "cancelled":
			return false, out.failure()
		}

		return false, nil // queued, running
	})
	if err != nil {
		return nil, err
	}

	content, citations := out.report()
	return &ami.Report{ID: id, Content: content, Citations: citations, Raw: raw}, nil
}

// agentRun is an Agent API run, polled by Research and streamed by ResearchStream.
type agentRun struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
	Output struct {
		Text       string          `json:"text"`
		Structured json.RawMessage `json:"structured"`
		Grounding  []struct {
			Citations []struct {
				URL   string `json:"url"`
				Title string `json:"title"`
			} `json:"citations"`
		} `json:"grounding"`
	} `json:"output"`
}

func (r *agentRun) failure() error {
	reason := ""
	if r.Error != nil {
		reason = r.Error.Message
	}

	return httpx.TaskFailed(provider, r.ID, r.Status, reason)
}

// report returns the structured output if there is one, else the text, and
// the deduplicated citations (they're grouped per output field, so URLs repeat).
func (r *agentRun) report() (string, []ami.Citation) {
	var citations []ami.Citation
	for _, g := range r.Output.Grounding {
		for _, ct := range g.Citations {
			citations = append(citations, ami.Citation{Title: ct.Title, URL: ct.URL})
		}
	}

	return cmp.Or(httpx.Text(r.Output.Structured), r.Output.Text), httpx.Dedupe(citations)
}
