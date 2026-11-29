package youcom

import (
	"cmp"
	"context"
	"encoding/json"
	"iter"
	"net/url"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.ResearchStreamer = (*Client)(nil)

// ResearchStream starts a background task (or resumes ResumeID) and follows
// its event stream. You.com streams status only, not report text, so progress
// chunks come first and the full report arrives in the final chunk, fetched
// once the task completes. Every chunk carries the task ID.
func (c *Client) ResearchStream(ctx context.Context, req ami.ResearchRequest) iter.Seq2[ami.Chunk, error] {
	return func(yield func(ami.Chunk, error) bool) {
		id, err := c.startResearch(ctx, req)
		if err != nil {
			yield(ami.Chunk{}, err)
			return
		}

		final := func() {
			// Already finished, so this returns after one status check.
			rep, err := c.Research(ctx, ami.ResearchRequest{ResumeID: id})
			if err != nil {
				yield(ami.Chunk{}, err)
				return
			}

			yield(ami.Chunk{Text: rep.Content, Citations: rep.Citations, ID: id, Raw: rep.Raw}, nil)
		}

		streamURL := c.researchBase + "/v1/research/" + url.PathEscape(id) + "/stream"
		for ev, err := range c.hc.Stream(ctx, "GET", streamURL, nil, nil) {
			if err != nil {
				yield(ami.Chunk{}, err)
				return
			}

			switch ev.Name {
			case "completed":
				final()
				return
			case "failed", "cancelled":
				var e struct {
					Data struct {
						Message string `json:"message"`
						Error   string `json:"error"`
					} `json:"data"`
				}

				_ = json.Unmarshal(ev.Data, &e)
				yield(ami.Chunk{}, httpx.TaskFailed(provider, id, ev.Name, cmp.Or(e.Data.Error, e.Data.Message)))
				return
			}

			if !yield(ami.Chunk{ID: id, Raw: ev.Data}, nil) {
				return
			}
		}

		final() // the stream closed without a terminal event; poll for the outcome
	}
}
