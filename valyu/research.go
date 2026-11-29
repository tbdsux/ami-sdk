package valyu

import (
	"context"
	"encoding/json"
	"net/url"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Researcher = (*Client)(nil)

// ResearchOptions are optional DeepResearch fields. The API rejects unknown fields.
type ResearchOptions struct {
	Mode string `json:"mode,omitempty"` // instant, fast, standard (default), heavy, max
	// OutputFormats defaults to ["markdown"]. Pass a JSON schema object instead for structured output.
	OutputFormats    []any    `json:"output_formats,omitempty"`
	ResearchStrategy string   `json:"research_strategy,omitempty"`
	ReportFormat     string   `json:"report_format,omitempty"`
	URLs             []string `json:"urls,omitempty"` // pages the research must read, max 50
}

// Research runs a DeepResearch task. The max mode can take up to 90 minutes.
func (c *Client) Research(ctx context.Context, req ami.ResearchRequest) (*ami.Report, error) {
	id, err := c.startResearch(ctx, req)
	if err != nil {
		return nil, err
	}

	var out struct {
		Status  string          `json:"status"`
		Output  json.RawMessage `json:"output"` // markdown string, or an object for structured output
		Error   string          `json:"error"`
		Sources []struct {
			Title string `json:"title"`
			URL   string `json:"url"`
		} `json:"sources"`
	}

	var raw json.RawMessage
	err = httpx.Poll(ctx, provider, id, func() (bool, error) {
		r, err := c.hc.Do(ctx, "GET", c.base+"/v1/deepresearch/tasks/"+url.PathEscape(id)+"/status", nil, nil, &out)
		raw = r
		if err != nil {
			return false, err
		}

		switch out.Status {
		case "completed":
			return true, nil
		case "failed", "cancelled":
			return false, httpx.TaskFailed(provider, id, out.Status, out.Error)
		}

		return false, nil // queued, running (awaiting_input/paused only happen with hitl)
	})
	if err != nil {
		return nil, err
	}

	rep := &ami.Report{ID: id, Content: httpx.Text(out.Output), Raw: raw}
	for _, s := range out.Sources {
		rep.Citations = append(rep.Citations, ami.Citation{Title: s.Title, URL: s.URL})
	}

	return rep, nil
}

// startResearch returns req.ResumeID, or starts a DeepResearch task and returns its ID.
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
		ID string `json:"deepresearch_id"`
	}
	if _, err := c.hc.Do(ctx, "POST", c.base+"/v1/deepresearch/tasks", nil, body, &created); err != nil {
		return "", err
	}

	if created.ID == "" {
		return "", httpx.TaskFailed(provider, "?", "not started", "no deepresearch_id in response")
	}

	return created.ID, nil
}
