package jina

import (
	"context"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Researcher = (*Client)(nil)

// ResearchOptions are optional DeepSearch fields.
type ResearchOptions struct {
	ReasoningEffort string   `json:"reasoning_effort,omitempty"` // low, medium (default), high
	BudgetTokens    int      `json:"budget_tokens,omitempty"`    // overrides ReasoningEffort
	MaxAttempts     int      `json:"max_attempts,omitempty"`     // overrides ReasoningEffort
	BoostHostnames  []string `json:"boost_hostnames,omitempty"`
	BadHostnames    []string `json:"bad_hostnames,omitempty"`
	OnlyHostnames   []string `json:"only_hostnames,omitempty"`
}

// Research collects ResearchStream. Report.ID is empty and Report.Raw is the last stream event.
func (c *Client) Research(ctx context.Context, req ami.ResearchRequest) (*ami.Report, error) {
	text, citations, raw, err := httpx.Collect(c.ResearchStream(ctx, req))
	if err != nil {
		return nil, err
	}

	return &ami.Report{Content: text, Citations: citations, Raw: raw}, nil
}
