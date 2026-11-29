package brave

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var (
	_ ami.AnswerStreamer   = (*Client)(nil)
	_ ami.ResearchStreamer = (*Client)(nil)
)

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// AnswerStream streams an answer. Citations arrive inline as Brave streams them;
// they have URLs but no titles.
func (c *Client) AnswerStream(ctx context.Context, req ami.AnswerRequest) iter.Seq2[ami.Chunk, error] {
	o, err := httpx.Opts[AnswerOptions](provider, req.Options)
	if err != nil {
		return httpx.Fail(err)
	}

	body := struct {
		Model           string    `json:"model"`
		Messages        []message `json:"messages"`
		Stream          bool      `json:"stream"`
		EnableCitations bool      `json:"enable_citations"`
		*AnswerOptions
	}{"brave", []message{{"user", req.Query}}, true, true, o}

	return c.chat(ctx, body, []string{"citation", "usage"}, nil)
}

// ResearchStream runs research mode. Its queries, thinking and progress arrive
// as progress chunks (read Raw); only the final answer is streamed as text.
// Research mode can't return citations, so chunks carry none.
func (c *Client) ResearchStream(ctx context.Context, req ami.ResearchRequest) iter.Seq2[ami.Chunk, error] {
	if req.ResumeID != "" {
		return httpx.Fail(errors.New("brave: research runs are synchronous and can't be resumed"))
	}

	o, err := httpx.Opts[ResearchOptions](provider, req.Options)
	if err != nil {
		return httpx.Fail(err)
	}

	body := struct {
		Model          string    `json:"model"`
		Messages       []message `json:"messages"`
		Stream         bool      `json:"stream"`
		EnableResearch bool      `json:"enable_research"`
		*ResearchOptions
	}{"brave", []message{{"user", req.Query}}, true, true, o}

	hide := []string{"queries", "analyzing", "thinking", "progress", "blindspots", "usage"}
	return c.chat(ctx, body, hide, []string{"answer"})
}

// chat streams /res/v1/chat/completions, removing Brave's inline tags from the
// text and turning <citation>{json}</citation> tags into citations.
func (c *Client) chat(ctx context.Context, body any, hide, unwrap []string) iter.Seq2[ami.Chunk, error] {
	return httpx.Lazy(func() iter.Seq2[ami.Chunk, error] {
		events := &chatEvents{}
		events.filter = httpx.TagFilter{Hide: hide, Unwrap: unwrap, OnHidden: events.hidden}
		chunks := c.hc.Chunks(ctx, "POST", c.base+"/res/v1/chat/completions", nil, body, events.parse)
		return httpx.Then(chunks, events.filter.Flush)
	})
}

// chatEvents maps chat completion chunks to chunks through a tag filter.
type chatEvents struct {
	filter httpx.TagFilter
	cites  []ami.Citation // citations found in the current delta
}

func (c *chatEvents) parse(ev httpx.Event) (ami.Chunk, bool, error) {
	var d struct {
		Choices []struct {
			Delta struct {
				Content string `json:"content"`
			} `json:"delta"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(ev.Data, &d); err != nil {
		return ami.Chunk{}, false, fmt.Errorf("%s: decode stream event: %w", provider, err)
	}

	if len(d.Choices) == 0 {
		return ami.Chunk{}, true, nil
	}

	c.cites = nil
	text := c.filter.Feed(d.Choices[0].Delta.Content)
	return ami.Chunk{Text: text, Citations: c.cites}, true, nil
}

// hidden turns a <citation>{json}</citation> tag into a citation; other hidden tags are dropped.
func (c *chatEvents) hidden(tag, content string) {
	var ct struct {
		URL string `json:"url"`
	}
	if tag == "citation" && json.Unmarshal([]byte(content), &ct) == nil && ct.URL != "" {
		c.cites = append(c.cites, ami.Citation{URL: ct.URL})
	}
}
