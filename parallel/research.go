package parallel

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Researcher = (*Client)(nil)

// ResearchOptions are optional Task API fields.
type ResearchOptions struct {
	// Processor sets depth and price: lite, base, core, core2x, pro (default here),
	// ultra, ultra2x, ultra4x, ultra8x. pro typically takes 2-10 minutes, ultra8x up to 2 hours.
	Processor string
	// OutputSchema defaults to {"type":"text"}, a markdown report. Use
	// {"type":"json","json_schema":{...}} for structured output.
	OutputSchema any
	SourcePolicy *SourcePolicy
}

// Research starts a task run, polls its status, then fetches the result.
func (c *Client) Research(ctx context.Context, req ami.ResearchRequest) (*ami.Report, error) {
	id, err := c.startResearch(ctx, req)
	if err != nil {
		return nil, err
	}

	runURL := c.base + "/v1/tasks/runs/" + url.PathEscape(id)
	if err := c.waitResearch(ctx, id, runURL); err != nil {
		return nil, err
	}

	return c.researchResult(ctx, id, runURL)
}

// startResearch returns req.ResumeID, or starts a task run and returns its ID.
func (c *Client) startResearch(ctx context.Context, req ami.ResearchRequest) (string, error) {
	o, err := httpx.Opts[ResearchOptions](provider, req.Options)
	if err != nil || req.ResumeID != "" {
		return req.ResumeID, err
	}

	type taskSpec struct {
		OutputSchema any `json:"output_schema"`
	}

	body := struct {
		Input        string        `json:"input"`
		Processor    string        `json:"processor"`
		TaskSpec     taskSpec      `json:"task_spec"`
		SourcePolicy *SourcePolicy `json:"source_policy,omitempty"`
	}{Input: req.Query, Processor: "pro", TaskSpec: taskSpec{map[string]string{"type": "text"}}}

	if o != nil {
		body.Processor = cmp.Or(o.Processor, body.Processor)
		if o.OutputSchema != nil {
			body.TaskSpec.OutputSchema = o.OutputSchema
		}

		body.SourcePolicy = o.SourcePolicy
	}

	var created struct {
		ID string `json:"run_id"`
	}
	if _, err := c.hc.Do(ctx, "POST", c.base+"/v1/tasks/runs", nil, body, &created); err != nil {
		return "", err
	}

	if created.ID == "" {
		return "", httpx.TaskFailed(provider, "?", "not started", "no run_id in response")
	}

	return created.ID, nil
}

// waitResearch polls the run until it completes.
func (c *Client) waitResearch(ctx context.Context, id, runURL string) error {
	return httpx.Poll(ctx, provider, id, func() (bool, error) {
		var run struct {
			Status string `json:"status"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if _, err := c.hc.Do(ctx, "GET", runURL, nil, nil, &run); err != nil {
			return false, err
		}

		switch run.Status {
		case "completed":
			return true, nil
		case "failed", "cancelled":
			reason := ""
			if run.Error != nil {
				reason = run.Error.Message
			}

			return false, httpx.TaskFailed(provider, id, run.Status, reason)
		}

		return false, nil // queued, running, action_required, cancelling
	})
}

// researchResult fetches a completed run's output.
func (c *Client) researchResult(ctx context.Context, id, runURL string) (*ami.Report, error) {
	var out struct {
		Output struct {
			Content json.RawMessage `json:"content"` // a string for text, an object for json
			Basis   []struct {
				Citations []struct {
					URL   string `json:"url"`
					Title string `json:"title"`
				} `json:"citations"`
			} `json:"basis"`
		} `json:"output"`
	}

	raw, err := c.hc.Do(ctx, "GET", runURL+"/result", nil, nil, &out)
	if err != nil {
		if ctx.Err() != nil {
			return nil, &ami.PendingError{Provider: provider, ID: id, Err: ctx.Err()}
		}

		return nil, err
	}

	// Citations are grouped per output field, so the same URL can repeat.
	rep := &ami.Report{ID: id, Content: httpx.Text(out.Output.Content), Raw: raw}
	for _, b := range out.Output.Basis {
		for _, ct := range b.Citations {
			rep.Citations = append(rep.Citations, ami.Citation{Title: ct.Title, URL: ct.URL})
		}
	}

	rep.Citations = httpx.Dedupe(rep.Citations)
	return rep, nil
}
