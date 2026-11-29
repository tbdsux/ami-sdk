package jina

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.ResearchStreamer = (*Client)(nil)

// ResearchStream streams a DeepSearch run. Its <think> reasoning is removed
// from the text (it stays in each chunk's Raw).
func (c *Client) ResearchStream(ctx context.Context, req ami.ResearchRequest) iter.Seq2[ami.Chunk, error] {
	if req.ResumeID != "" {
		return httpx.Fail(errors.New("jina: DeepSearch runs are synchronous and can't be resumed"))
	}

	o, err := httpx.Opts[ResearchOptions](provider, req.Options)
	if err != nil {
		return httpx.Fail(err)
	}

	type message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}

	body := struct {
		Model    string    `json:"model"`
		Messages []message `json:"messages"`
		Stream   bool      `json:"stream"` // non-streaming requests time out on long runs
		*ResearchOptions
	}{"jina-deepsearch-v1", []message{{"user", req.Query}}, true, o}

	return httpx.Lazy(func() iter.Seq2[ami.Chunk, error] {
		events := &deepSearchEvents{filter: httpx.TagFilter{Hide: []string{"think"}}}
		chunks := c.hc.Chunks(ctx, "POST", c.deepBase+"/v1/chat/completions", nil, body, events.parse)
		return httpx.Then(chunks, events.filter.Flush)
	})
}

// deepSearchEvents maps DeepSearch chat chunks to chunks, filtering out <think> blocks.
type deepSearchEvents struct{ filter httpx.TagFilter }

func (d *deepSearchEvents) parse(ev httpx.Event) (ami.Chunk, bool, error) {
	var e struct {
		Choices []struct {
			Delta struct {
				Content     string `json:"content"`
				Annotations []struct {
					URLCitation ami.Citation `json:"url_citation"`
				} `json:"annotations"`
			} `json:"delta"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(ev.Data, &e); err != nil {
		return ami.Chunk{}, false, fmt.Errorf("%s: decode stream event: %w", provider, err)
	}

	if len(e.Choices) == 0 {
		return ami.Chunk{}, true, nil
	}

	delta := e.Choices[0].Delta
	ch := ami.Chunk{Text: d.filter.Feed(delta.Content)}
	for _, a := range delta.Annotations {
		if a.URLCitation.URL != "" {
			ch.Citations = append(ch.Citations, a.URLCitation)
		}
	}

	return ch, true, nil
}
