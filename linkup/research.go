package linkup

import (
	"context"
	"encoding/json"
	"net/url"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Researcher = (*Client)(nil)

// ResearchOptions are optional /research fields. The endpoint is in beta.
type ResearchOptions struct {
	Mode           string `json:"mode,omitempty"`           // answer, auto (default), investigate, research
	ReasoningDepth string `json:"reasoningDepth,omitempty"` // S, M, L (default), XL; billed per call by depth
	// StructuredOutputSchema is a JSON schema string with an object root. Setting it
	// makes Report.Content the JSON object instead of a cited answer.
	StructuredOutputSchema string   `json:"structuredOutputSchema,omitempty"`
	IncludeDomains         []string `json:"includeDomains,omitempty"`
	ExcludeDomains         []string `json:"excludeDomains,omitempty"`
	FromDate               string   `json:"fromDate,omitempty"` // YYYY-MM-DD
	ToDate                 string   `json:"toDate,omitempty"`
}

// Research runs a /research task and polls for the result.
func (c *Client) Research(ctx context.Context, req ami.ResearchRequest) (*ami.Report, error) {
	o, err := httpx.Opts[ResearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	structured := o != nil && o.StructuredOutputSchema != ""
	id, err := c.startResearch(ctx, req, o, structured)
	if err != nil {
		return nil, err
	}

	output, raw, err := c.waitResearch(ctx, id)
	if err != nil {
		return nil, err
	}

	rep := &ami.Report{ID: id, Raw: raw}
	if structured {
		rep.Content = string(output)
		return rep, nil
	}

	var answer struct {
		Answer  string `json:"answer"`
		Sources []struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(output, &answer); err != nil {
		return nil, httpx.TaskFailed(provider, id, "completed", "decode output: "+err.Error())
	}

	rep.Content = answer.Answer
	for _, s := range answer.Sources {
		rep.Citations = append(rep.Citations, ami.Citation{Title: s.Name, URL: s.URL})
	}

	return rep, nil
}

// startResearch returns req.ResumeID, or starts a task and returns its ID.
func (c *Client) startResearch(
	ctx context.Context, req ami.ResearchRequest, o *ResearchOptions, structured bool,
) (string, error) {
	if req.ResumeID != "" {
		return req.ResumeID, nil
	}

	body := struct {
		Q          string `json:"q"`
		OutputType string `json:"outputType"`
		*ResearchOptions
	}{req.Query, "sourcedAnswer", o}

	if structured {
		body.OutputType = "structured"
	}

	var created struct {
		ID string `json:"id"`
	}
	if _, err := c.hc.Do(ctx, "POST", c.base+"/v1/research", nil, body, &created); err != nil {
		return "", err
	}

	if created.ID == "" {
		return "", httpx.TaskFailed(provider, "?", "not started", "no id in response")
	}

	return created.ID, nil
}

// waitResearch polls the task until it completes and returns its output.
func (c *Client) waitResearch(ctx context.Context, id string) (json.RawMessage, json.RawMessage, error) {
	var out struct {
		Status string          `json:"status"`
		Error  string          `json:"error"`
		Output json.RawMessage `json:"output"`
	}

	var raw json.RawMessage
	err := httpx.Poll(ctx, provider, id, func() (bool, error) {
		r, err := c.hc.Do(ctx, "GET", c.base+"/v1/research/"+url.PathEscape(id), nil, nil, &out)
		raw = r
		if err != nil {
			return false, err
		}

		switch out.Status {
		case "completed":
			return true, nil
		case "failed":
			return false, httpx.TaskFailed(provider, id, out.Status, out.Error)
		}

		return false, nil // pending, processing
	})

	return out.Output, raw, err
}
