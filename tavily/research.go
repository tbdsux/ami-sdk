package tavily

import (
	"context"
	"encoding/json"
	"net/url"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Researcher = (*Client)(nil)

// ResearchOptions are optional /research fields.
type ResearchOptions struct {
	Model string `json:"model,omitempty"` // mini, pro, auto (default)
	// OutputSchema is a JSON schema; Report.Content becomes the matching JSON.
	OutputSchema   any      `json:"output_schema,omitempty"`
	CitationFormat string   `json:"citation_format,omitempty"` // numbered (default), mla, apa, chicago
	OutputLength   string   `json:"output_length,omitempty"`   // short, standard (default), long
	IncludeDomains []string `json:"include_domains,omitempty"` // soft preference, max 20
	ExcludeDomains []string `json:"exclude_domains,omitempty"` // hard block, max 20
}

// Research starts a research task and polls until it finishes.
func (c *Client) Research(ctx context.Context, req ami.ResearchRequest) (*ami.Report, error) {
	id, err := c.startResearch(ctx, req)
	if err != nil {
		return nil, err
	}

	var out struct {
		Status  string          `json:"status"`
		Content json.RawMessage `json:"content"` // a string, or an object with OutputSchema
		Sources []struct {
			Title string `json:"title"`
			URL   string `json:"url"`
		} `json:"sources"`
	}

	var raw json.RawMessage
	err = httpx.Poll(ctx, provider, id, func() (bool, error) {
		// 202 while pending or in_progress, 200 once completed or failed.
		r, err := c.hc.Do(ctx, "GET", c.base+"/research/"+url.PathEscape(id), nil, nil, &out)
		raw = r
		if err != nil {
			return false, err
		}

		switch out.Status {
		case "completed":
			return true, nil
		case "failed":
			return false, httpx.TaskFailed(provider, id, out.Status, "") // Tavily gives no reason
		}

		return false, nil
	})
	if err != nil {
		return nil, err
	}

	rep := &ami.Report{ID: id, Content: httpx.Text(out.Content), Raw: raw}
	for _, s := range out.Sources {
		rep.Citations = append(rep.Citations, ami.Citation{Title: s.Title, URL: s.URL})
	}

	return rep, nil
}

// startResearch returns req.ResumeID, or starts a research task and returns its ID.
func (c *Client) startResearch(ctx context.Context, req ami.ResearchRequest) (string, error) {
	o, err := httpx.Opts[ResearchOptions](provider, req.Options)
	if err != nil || req.ResumeID != "" {
		return req.ResumeID, err
	}

	body := struct {
		Input string `json:"input"`
		*ResearchOptions
	}{req.Query, o}

	var created struct {
		ID string `json:"request_id"`
	}
	if _, err := c.hc.Do(ctx, "POST", c.base+"/research", nil, body, &created); err != nil {
		return "", err
	}

	if created.ID == "" {
		return "", httpx.TaskFailed(provider, "?", "not started", "no request_id in response")
	}

	return created.ID, nil
}
