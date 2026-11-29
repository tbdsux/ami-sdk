package youcom

import (
	"context"
	"encoding/json"
	"net/url"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Researcher = (*Client)(nil)

// ResearchOptions are optional /v1/research fields.
type ResearchOptions struct {
	// ResearchEffort is lite (<10 s), standard (default, ~10-30 s), deep (<2 min),
	// exhaustive (<5 min) or frontier (up to hours).
	ResearchEffort string         `json:"research_effort,omitempty"`
	SourceControl  *SourceControl `json:"source_control,omitempty"`
	// OutputSchema is a JSON schema (not allowed with lite); Report.Content becomes the matching JSON.
	OutputSchema any `json:"output_schema,omitempty"`
}

// SourceControl is in beta. IncludeDomains can't be combined with the other domain lists.
type SourceControl struct {
	IncludeDomains []string `json:"include_domains,omitempty"`
	ExcludeDomains []string `json:"exclude_domains,omitempty"`
	BoostDomains   []string `json:"boost_domains,omitempty"`
	Freshness      string   `json:"freshness,omitempty"` // day, week, month, year, or YYYY-MM-DDtoYYYY-MM-DD
	Country        string   `json:"country,omitempty"`
}

// Research runs a research task in background mode and polls for the result.
func (c *Client) Research(ctx context.Context, req ami.ResearchRequest) (*ami.Report, error) {
	id, err := c.startResearch(ctx, req)
	if err != nil {
		return nil, err
	}

	var out struct {
		Status string `json:"status"`
		Error  string `json:"error"`
		Result *struct {
			Output struct {
				Content json.RawMessage `json:"content"` // a string, or an object with OutputSchema
				Sources []struct {
					URL   string `json:"url"`
					Title string `json:"title"`
				} `json:"sources"`
			} `json:"output"`
		} `json:"result"`
	}

	var raw json.RawMessage
	err = httpx.Poll(ctx, provider, id, func() (bool, error) {
		r, err := c.hc.Do(ctx, "GET", c.researchBase+"/v1/research/"+url.PathEscape(id), nil, nil, &out)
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

		return false, nil // queued, running
	})
	if err != nil {
		return nil, err
	}

	rep := &ami.Report{ID: id, Raw: raw}
	if out.Result != nil {
		rep.Content = httpx.Text(out.Result.Output.Content)
		for _, s := range out.Result.Output.Sources {
			rep.Citations = append(rep.Citations, ami.Citation{Title: s.Title, URL: s.URL})
		}
	}

	return rep, nil
}

// startResearch returns req.ResumeID, or starts a background task and returns its ID.
// Background mode works for every effort and lets a slow run be resumed.
func (c *Client) startResearch(ctx context.Context, req ami.ResearchRequest) (string, error) {
	o, err := httpx.Opts[ResearchOptions](provider, req.Options)
	if err != nil || req.ResumeID != "" {
		return req.ResumeID, err
	}

	body := struct {
		Input      string `json:"input"`
		Background bool   `json:"background"`
		*ResearchOptions
	}{req.Query, true, o}

	var created struct {
		ID string `json:"task_id"`
	}
	if _, err := c.hc.Do(ctx, "POST", c.researchBase+"/v1/research", nil, body, &created); err != nil {
		return "", err
	}

	if created.ID == "" {
		return "", httpx.TaskFailed(provider, "?", "not started", "no task_id in response")
	}

	return created.ID, nil
}
