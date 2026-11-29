package perplexity

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

var _ ami.Researcher = (*Client)(nil)

// ResearchOptions are optional Agent API fields. Without Effort or Model,
// Effort is "high", which replaces the retired sonar-deep-research model.
type ResearchOptions struct {
	Effort       string `json:"effort,omitempty"`       // fast, low, medium, high, xhigh
	Model        string `json:"model,omitempty"`        // provider/model, e.g. openai/gpt-5.6-sol
	MaxSteps     int    `json:"max_steps,omitempty"`    // 1-500; set it when using Model
	Instructions string `json:"instructions,omitempty"` // system prompt
	// ResponseFormat requests structured output:
	// {"type":"json_schema","json_schema":{"name":"...","schema":{...}}}.
	ResponseFormat any `json:"response_format,omitempty"`
}

// The retired sonar-deep-research model wrapped its reasoning in <think> tags; strip any that appear.
var thinkTags = regexp.MustCompile(`(?s)<think>.*?</think>\s*`)

// Research runs an Agent API request in background mode and polls for the result.
func (c *Client) Research(ctx context.Context, req ami.ResearchRequest) (*ami.Report, error) {
	o, err := httpx.Opts[ResearchOptions](provider, req.Options)
	if err != nil {
		return nil, err
	}

	id := req.ResumeID
	if id == "" {
		var created struct {
			ID string `json:"id"`
		}

		body := researchBody(req.Query, o, false)
		if _, err := c.hc.Do(ctx, "POST", c.base+"/v1/agent", nil, body, &created); err != nil {
			return nil, err
		}

		if created.ID == "" {
			return nil, httpx.TaskFailed(provider, "?", "not started", "no id in response")
		}

		id = created.ID
	}

	var out agentResponse
	var raw json.RawMessage
	// shortcut: docs show both /v1/agent/{id} and /v1/responses/{id} for polling; switch if the first 404s live.
	err = httpx.Poll(ctx, provider, id, func() (bool, error) {
		r, err := c.hc.Do(ctx, "GET", c.base+"/v1/agent/"+url.PathEscape(id), nil, nil, &out)
		raw = r
		if err != nil {
			return false, err
		}

		switch out.Status {
		case "completed":
			return true, nil
		case "failed", "cancelled", "incomplete":
			return false, httpx.TaskFailed(provider, id, out.Status, out.errorMessage())
		}

		return false, nil // queued, in_progress (also while paused at a token limit)
	})
	if err != nil {
		return nil, err
	}

	content, citations := out.parse()
	return &ami.Report{ID: id, Content: content, Citations: citations, Raw: raw}, nil
}

// researchBody runs in background mode, so the run survives a dropped
// connection and can be collected by ID.
func researchBody(query string, o *ResearchOptions, stream bool) any {
	body := struct {
		Input      string `json:"input"`
		Background bool   `json:"background"`
		Stream     bool   `json:"stream,omitempty"`
		ResearchOptions
	}{Input: query, Background: true, Stream: stream}

	if o != nil {
		body.ResearchOptions = *o
	}

	if body.Effort == "" && body.Model == "" {
		body.Effort = "high"
	}

	return body
}

// agentResponse is the Agent API response, shared by Answer and Research.
type agentResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
	Output []struct {
		Type    string `json:"type"` // message or search_results; order isn't guaranteed
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Results []struct {
			Title string `json:"title"`
			URL   string `json:"url"`
		} `json:"results"`
	} `json:"output"`
}

func (r *agentResponse) errorMessage() string {
	if r.Error != nil {
		return r.Error.Message
	}

	return ""
}

// parse joins the message text and collects search results as citations.
func (r *agentResponse) parse() (string, []ami.Citation) {
	var text []string
	var citations []ami.Citation
	for _, item := range r.Output {
		for _, part := range item.Content {
			if item.Type == "message" && part.Type == "output_text" {
				text = append(text, part.Text)
			}
		}

		for _, res := range item.Results {
			citations = append(citations, ami.Citation{Title: res.Title, URL: res.URL})
		}
	}

	return strings.TrimSpace(thinkTags.ReplaceAllString(strings.Join(text, "\n"), "")), httpx.Dedupe(citations)
}
