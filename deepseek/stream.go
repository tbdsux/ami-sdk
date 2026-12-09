package deepseek

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.AnswerStreamer = (*Client)(nil)

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type typed struct {
	Type string `json:"type"`
}

// AnswerStream streams a chat completion with the deepseek_web_search tool on
// POST /chat/completions. Search progress arrives as progress chunks (read Raw);
// citations arrive once, in the last chunk.
func (c *Client) AnswerStream(ctx context.Context, req ami.AnswerRequest) iter.Seq2[ami.Chunk, error] {
	o, err := httpx.Opts[AnswerOptions](provider, req.Options)
	if err != nil {
		return httpx.Fail(err)
	}

	// Plain web search needs thinking off, so say so rather than rely on the model's default.
	thinking := typed{"disabled"}
	if o != nil && o.Thinking {
		thinking = typed{"enabled"}
	}

	body := struct {
		Model    string    `json:"model"`
		Messages []message `json:"messages"`
		Tools    []typed   `json:"tools"`
		Thinking typed     `json:"thinking"`
		Stream   bool      `json:"stream"`
	}{"deepseek-flash", []message{{"user", req.Query}}, []typed{{"deepseek_web_search"}}, thinking, true}

	return c.hc.Chunks(ctx, "POST", c.base+"/chat/completions", nil, body, parseChat)
}

// parseChat maps one chat completion chunk. A failed generation ends the stream
// with an error event instead of [DONE].
func parseChat(ev httpx.Event) (ami.Chunk, bool, error) {
	var e struct {
		Choices []struct {
			Delta struct {
				Content     string `json:"content"`
				Annotations []struct {
					URLCitation struct {
						URL   string `json:"url"`
						Title string `json:"title"`
					} `json:"url_citation"`
				} `json:"annotations"`
			} `json:"delta"`
		} `json:"choices"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(ev.Data, &e); err != nil {
		return ami.Chunk{}, false, fmt.Errorf("%s: decode stream event: %w", provider, err)
	}

	if e.Error != nil {
		return ami.Chunk{}, false, fmt.Errorf("%s: answer failed: %s", provider, e.Error.Message)
	}

	if len(e.Choices) == 0 {
		return ami.Chunk{}, true, nil
	}

	d := e.Choices[0].Delta
	ch := ami.Chunk{Text: d.Content}
	for _, a := range d.Annotations {
		ch.Citations = append(ch.Citations, ami.Citation{Title: a.URLCitation.Title, URL: a.URLCitation.URL})
	}

	return ch, true, nil
}
