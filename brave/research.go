package brave

import (
	"context"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

// Research mode only runs when streaming, so Research collects ResearchStream.
var _ ami.Researcher = (*Client)(nil)

// ResearchOptions are optional research-mode fields. A run can take up to 5 minutes.
type ResearchOptions struct {
	Country       string `json:"country,omitempty"`
	Language      string `json:"language,omitempty"`
	MaxQueries    int    `json:"research_maximum_number_of_queries,omitempty"`    // 1-50, default 20
	MaxIterations int    `json:"research_maximum_number_of_iterations,omitempty"` // 1-5, default 4
	MaxSeconds    int    `json:"research_maximum_number_of_seconds,omitempty"`    // 1-300, default 180
}

// Research collects ResearchStream. Report.ID is empty and Report.Raw is the last stream event.
func (c *Client) Research(ctx context.Context, req ami.ResearchRequest) (*ami.Report, error) {
	text, citations, raw, err := httpx.Collect(c.ResearchStream(ctx, req))
	if err != nil {
		return nil, err
	}

	return &ami.Report{Content: text, Citations: citations, Raw: raw}, nil
}
