package amirouter

import (
	"context"

	ami "github.com/tbdsux/ami-sdk"
)

// Research implements ami.Researcher with POST /v1/research. To collect a job
// that returned *ami.PendingError, set ResumeID and Options{Provider: its Provider}.
func (c *Client) Research(ctx context.Context, req ami.ResearchRequest) (*ami.Report, error) {
	out, raw, err := c.post(ctx, "research", request{Query: req.Query, ResumeID: req.ResumeID}, req.Options)
	if err != nil {
		return nil, err
	}

	return &ami.Report{ID: out.ID, Content: out.Content, Citations: out.Citations, Raw: raw}, nil
}
