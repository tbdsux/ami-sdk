package tinyfish

import (
	"context"
	"encoding/json"
	"net/url"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Researcher = (*Client)(nil)

// ResearchOptions are optional research fields. Research must be enabled on
// the account (otherwise HTTP 403). Runs are billed per run: deep $2, max $3.
type ResearchOptions struct {
	Mode           string `json:"mode,omitempty"`            // deep (default, 5-20 min) or max (5-45 min)
	OutputLanguage string `json:"output_language,omitempty"` // BCP 47, e.g. en
}

// Research starts an async research run and polls until it finishes.
// Citations are URLs only; TinyFish returns no titles.
func (c *Client) Research(ctx context.Context, req ami.ResearchRequest) (*ami.Report, error) {
	id, err := c.startResearch(ctx, req)
	if err != nil {
		return nil, err
	}

	run, raw, err := c.waitResearch(ctx, id)
	if err != nil {
		return nil, err
	}

	rep := &ami.Report{ID: id, Content: run.DeepResult.Result, Raw: raw}
	for _, u := range run.DeepResult.Citations {
		rep.Citations = append(rep.Citations, ami.Citation{URL: u})
	}

	return rep, nil
}

// researchRun is a research run's status, as polled.
type researchRun struct {
	Status string `json:"status"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
	DeepResult struct {
		Result            string   `json:"result"`
		Citations         []string `json:"citations"`
		TerminationReason string   `json:"termination_reason"`
	} `json:"deep_result"`
}

// startResearch returns req.ResumeID, or starts an async run and returns its ID.
// It never retries: a second POST would start a second billed run.
func (c *Client) startResearch(ctx context.Context, req ami.ResearchRequest) (string, error) {
	o, err := httpx.Opts[ResearchOptions](provider, req.Options)
	if err != nil || req.ResumeID != "" {
		return req.ResumeID, err
	}

	body := struct {
		Query string `json:"query"`
		*ResearchOptions
	}{req.Query, o}

	var created struct {
		ID    string `json:"research_run_id"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}

	u := c.researchBase + "/v1/automation/run-research-async"
	if _, err := c.hc.Do(ctx, "POST", u, nil, body, &created); err != nil {
		return "", err
	}

	if created.ID == "" {
		reason := "no research_run_id in response"
		if created.Error != nil {
			reason = created.Error.Message
		}

		return "", httpx.TaskFailed(provider, "?", "not started", reason)
	}

	return created.ID, nil
}

// waitResearch polls the run until it finishes and returns its last status.
func (c *Client) waitResearch(ctx context.Context, id string) (*researchRun, json.RawMessage, error) {
	var run researchRun
	var raw json.RawMessage
	err := httpx.Poll(ctx, provider, id, func() (bool, error) {
		r, err := c.hc.Do(ctx, "GET", c.researchBase+"/v1/research-run/"+url.PathEscape(id), nil, nil, &run)
		raw = r
		if err != nil {
			return false, err
		}

		switch run.Status {
		case "COMPLETED":
			if run.DeepResult.TerminationReason == "synthesis_failed" {
				return false, httpx.TaskFailed(provider, id, "completed", "synthesis_failed, no report written")
			}

			return true, nil
		case "FAILED", "CANCELLED", "TIMED_OUT":
			reason := ""
			if run.Error != nil {
				reason = run.Error.Message
			}

			return false, httpx.TaskFailed(provider, id, run.Status, reason)
		}

		return false, nil // QUEUED, RUNNING
	})

	return &run, raw, err
}
