package ami_test

import (
	"cmp"
	"context"
	"strings"
	"testing"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

// sse builds a data-only event stream ending in [DONE].
func sse(events ...string) string {
	var b strings.Builder
	for _, e := range events {
		b.WriteString("data: ")
		b.WriteString(e)
		b.WriteString("\n\n")
	}

	return b.String() + "data: [DONE]\n\n"
}

// named builds one SSE event with an event: name.
func named(name, data string) string { return "event: " + name + "\ndata: " + data + "\n\n" }

var (
	braveResearchSSE = sse(
		`{"choices":[{"delta":{"content":"<queries>[\"go\"]</queries><progress>1/4</progress><ans"}}]}`,
		`{"choices":[{"delta":{"content":"wer>R"}}]}`,
		`{"choices":[{"delta":{"content":"</answer><usage>{\"cost\":1}</usage>"}}]}`)
	jinaSSE = sse(
		`{"choices":[{"delta":{"content":"<think>plan the "}}]}`,
		`{"choices":[{"delta":{"content":"search</think>R","annotations":[{"type":"url_citation","url_citation":{"title":"A","url":"https://a.com"}}]}}]}`)
)

func TestAnswerStream(t *testing.T) {
	urlOnly := []ami.Citation{{URL: "https://a.com"}}
	cases := []struct {
		call
		want []ami.Citation
	}{
		{call{"exa", "POST", "/answer", `"stream":true`, sse(
			`{"choices":[{"delta":{"content":"Hel"}}]}`,
			`{"choices":[{"delta":{"content":"lo"}}]}`,
			`{"citations":[{"url":"https://a.com","title":"A"}]}`,
			`{"costDollars":{"total":0.01}}`)}, cited},
		{call{"perplexity", "POST", "/v1/agent", `"stream":true`, sse(
			`{"type":"response.created","response":{"id":"resp_1","status":"queued"}}`,
			`{"type":"response.reasoning.search_results","results":[{"title":"A","url":"https://a.com"}]}`,
			`{"type":"response.output_text.delta","delta":"Hel"}`,
			`{"type":"response.output_text.delta","delta":"lo"}`,
			`{"type":"response.completed","response":{"id":"resp_1","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"Hello"}]}]}}`)}, cited},
		{call{"parallel", "POST", "/v1/responses", `"stream":true`, sse(
			`{"type":"response.created"}`,
			`{"type":"response.output_text.delta","delta":"Hello"}`,
			`{"type":"response.output_text.annotation.added","annotation":{"type":"url_citation","url":"https://a.com","title":"A"}}`,
			`{"type":"response.completed"}`)}, cited},
		{call{"brave", "POST", "/res/v1/chat/completions", `"stream":true,"enable_citations":true`, sse(
			`{"choices":[{"delta":{"content":"Hel"}}]}`,
			`{"choices":[{"delta":{"content":"lo<cita"}}]}`,
			`{"choices":[{"delta":{"content":"tion>{\"url\":\"https://a.com\",\"number\":1}</citation>"}}]}`,
			`{"choices":[{"delta":{"content":"<usage>{\"cost\":1}</usage>"}}]}`)}, urlOnly},
		{call{"deepseek", "POST", "/chat/completions", `"tools":[{"type":"deepseek_web_search"}],"thinking":{"type":"disabled"}`, sse(
			`{"choices":[{"delta":{"content":"Hel"}}],"server_tool_event":{"type":"call_started","step":0}}`,
			`{"choices":[{"delta":{"content":"lo"}}]}`,
			`{"choices":[{"delta":{"content":"","annotations":[{"type":"url_citation","url_citation":{"url":"https://a.com","title":"A","start_index":0,"end_index":5}}],"server_tool_calls":[]},"finish_reason":"stop"}]}`)}, cited},
	}
	if n := implementing[ami.AnswerStreamer](); len(cases) != n {
		t.Fatalf("%d answer stream cases for %d answer streamers", len(cases), n)
	}

	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			s := serve[ami.AnswerStreamer](t, tc.call)
			chunks := s.AnswerStream(context.Background(), ami.AnswerRequest{Query: "q"})
			text, citations, _, err := httpx.Collect(chunks)
			if err != nil {
				t.Fatal(err)
			}

			if text != "Hello" || len(citations) != 1 || citations[0] != tc.want[0] {
				t.Errorf("text=%q citations=%+v, want Hello and %+v", text, citations, tc.want)
			}
		})
	}
}

func TestResearchStream(t *testing.T) {
	fastPoll(t)
	cases := []struct {
		name, wantCreate string
		routes           routes
		wantID           string
		want             []ami.Citation
	}{
		{"exa", `"query":"q"`, routes{"POST /agent/runs": {
			named("agent_run.created", `{"id":"r1","status":"queued"}`) +
				": keep-alive\n\n" +
				named("agent_run.started", `{"id":"r1","status":"running"}`) +
				named("agent_run.completed", `{"id":"r1","status":"completed","output":{"text":"R","grounding":[{"citations":[{"url":"https://a.com","title":"A"}]}]}}`)},
		}, "r1", cited},
		{"perplexity", `"background":true,"stream":true`, routes{"POST /v1/agent": {sse(
			`{"type":"response.created","response":{"id":"r1","status":"queued"}}`,
			`{"type":"response.reasoning.search_results","results":[{"title":"A","url":"https://a.com"}]}`,
			`{"type":"response.output_text.delta","delta":"R"}`,
			`{"type":"response.completed","response":{"id":"r1","status":"completed","output":[]}}`)},
		}, "r1", cited},
		{"tavily", `"stream":true`, routes{"POST /research": {sse(
			`{"object":"chat.completion.chunk","choices":[{"delta":{"tool_calls":{"type":"tool_call"}}}]}`,
			`{"object":"chat.completion.chunk","choices":[{"delta":{"content":"R"}}]}`,
			`{"object":"chat.completion.chunk","choices":[{"delta":{"sources":[{"url":"https://a.com","title":"A"}]}}]}`) +
			"event: done\n\n"},
		}, "", cited},
		{"youcom", `"background":true`, routes{
			"POST /v1/research": {`{"task_id":"r1","status":"queued"}`},
			"GET /v1/research/r1/stream": {named("connected", `{"type":"connected","task_id":"r1"}`) +
				": ping - 2026-11-30T00:00:15Z\n\n" +
				named("completed", `{"type":"completed","data":{"message":"Task completed","error":null},"task_id":"r1"}`)},
			"GET /v1/research/r1": {`{"status":"completed","result":{"output":{"content":"R","sources":[{"url":"https://a.com","title":"A"}]}}}`},
		}, "r1", cited},
		{"tinyfish", `"query":"q"`, routes{"POST /v1/automation/run-research": {sse(
			`{"event":"created","research_run_id":"r1"}`,
			`{"event":"heartbeat"}`,
			`{"event":"plan_updated","iteration":1}`,
			`{"event":"final_result","result":"R","citations":["https://a.com"],"termination_reason":"planner_done"}`,
			`{"event":"done"}`)},
		}, "r1", []ami.Citation{{URL: "https://a.com"}}},
		{"brave", `"enable_research":true`, routes{"POST /res/v1/chat/completions": {braveResearchSSE}}, "", nil},
		{"jina", `"stream":true`, routes{"POST /v1/chat/completions": {jinaSSE}}, "", cited},
	}
	if n := implementing[ami.ResearchStreamer](); len(cases) != n {
		t.Fatalf("%d research stream cases for %d research streamers", len(cases), n)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := serveRoutes[ami.ResearchStreamer](t, tc.name, tc.wantCreate, tc.routes)
			text, citations, lastID := drainResearch(t, s)
			if text != "R" || lastID != tc.wantID {
				t.Errorf("text=%q id=%q, want R and %q", text, lastID, tc.wantID)
			}

			if len(citations) != len(tc.want) || (len(tc.want) > 0 && citations[0] != tc.want[0]) {
				t.Errorf("citations = %+v, want %+v", citations, tc.want)
			}
		})
	}
}

// drainResearch reads a whole research stream and returns its text, deduplicated
// citations, and the last task ID it reported.
func drainResearch(t *testing.T, s ami.ResearchStreamer) (string, []ami.Citation, string) {
	t.Helper()
	var text strings.Builder
	var citations []ami.Citation
	var lastID string
	for ch, err := range s.ResearchStream(context.Background(), ami.ResearchRequest{Query: "q"}) {
		if err != nil {
			t.Fatal(err)
		}

		text.WriteString(ch.Text)
		citations = append(citations, ch.Citations...)
		lastID = cmp.Or(ch.ID, lastID)
	}

	return text.String(), httpx.Dedupe(citations), lastID
}

func TestStreamErrorEvent(t *testing.T) {
	calls := []call{
		{"exa", "POST", "/answer", "", sse(
			`{"choices":[{"delta":{"content":"partial"}}]}`,
			`{"tag":"ERROR","payload":{"error":{"code":500,"message":"model overloaded"}}}`)},
		{"deepseek", "POST", "/chat/completions", "", sse(
			`{"choices":[{"delta":{"content":"partial"}}]}`,
			`{"choices":[],"error":{"message":"model overloaded","type":"server_error"}}`)},
	}

	for _, c := range calls {
		t.Run(c.provider, func(t *testing.T) {
			s := serve[ami.AnswerStreamer](t, c)
			text, _, _, err := httpx.Collect(s.AnswerStream(context.Background(), ami.AnswerRequest{Query: "q"}))
			if err == nil || !strings.Contains(err.Error(), "model overloaded") || text != "partial" {
				t.Fatalf("text=%q err=%v, want the partial text and the stream's error", text, err)
			}
		})
	}
}
