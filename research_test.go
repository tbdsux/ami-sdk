package ami_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
)

// routes maps "METHOD /path" to replies served in order; the last one repeats.
// A reply may start with "503:" (any 3-digit status) to set the HTTP status.
type routes map[string][]string

// serveRoutes checks auth and that every POST body contains wantCreate, and
// returns the provider's client as T.
func serveRoutes[T any](t *testing.T, name, wantCreate string, rs routes) T {
	t.Helper()
	p := providers[name]
	var mu sync.Mutex
	hits := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		if got := r.Header.Get(p.authHeader); p.authHeader != "" && got != p.authValue {
			t.Errorf("%s: %s header = %q, want %q", key, p.authHeader, got, p.authValue)
		}

		if body, _ := io.ReadAll(r.Body); r.Method == "POST" && !strings.Contains(string(body), wantCreate) {
			t.Errorf("%s body %s does not contain %s", key, body, wantCreate)
		}

		replies, ok := rs[key]
		if !ok {
			t.Errorf("unexpected request %s", key)
			http.NotFound(w, r)
			return
		}

		mu.Lock()
		reply := replies[min(hits[key], len(replies)-1)]
		hits[key]++
		mu.Unlock()

		if code, err := strconv.Atoi(reply[:min(3, len(reply))]); err == nil && len(reply) > 3 && reply[3] == ':' {
			w.WriteHeader(code)
			reply = reply[4:]
		}

		w.Write([]byte(reply))
	}))

	t.Cleanup(srv.Close)
	v, ok := p.new(ami.Config{APIKey: "k", BaseURL: srv.URL}).(T)
	if !ok {
		t.Fatalf("%s client does not implement %T", name, (*T)(nil))
	}

	return v
}

func fastPoll(t *testing.T) {
	old := httpx.PollInterval
	httpx.PollInterval = time.Millisecond
	t.Cleanup(func() { httpx.PollInterval = old })
}

var cited = []ami.Citation{{Title: "A", URL: "https://a.com"}}

func TestResearch(t *testing.T) {
	fastPoll(t)
	cases := []struct {
		name       string
		wantCreate string
		routes     routes
		want       []ami.Citation
	}{
		{"exa", `"query":"q"`, routes{
			"POST /agent/runs": {`{"id":"r1","status":"queued"}`},
			"GET /agent/runs/r1": {`{"status":"running"}`,
				`{"status":"completed","output":{"text":"R","structured":null,"grounding":[{"citations":[{"url":"https://a.com","title":"A"}]},{"citations":[{"url":"https://a.com","title":"A"}]}]}}`},
		}, cited},
		{"tavily", `"input":"q"`, routes{
			"POST /research": {`{"request_id":"r1","status":"pending"}`},
			"GET /research/r1": {`202:{"status":"in_progress"}`,
				`{"status":"completed","content":"R","sources":[{"title":"A","url":"https://a.com"}]}`},
		}, cited},
		{"parallel", `"processor":"pro","task_spec":{"output_schema":{"type":"text"}}`, routes{
			"POST /v1/tasks/runs":          {`{"run_id":"r1","status":"queued"}`},
			"GET /v1/tasks/runs/r1":        {`{"status":"running"}`, `{"status":"completed"}`},
			"GET /v1/tasks/runs/r1/result": {`{"output":{"type":"text","content":"R","basis":[{"citations":[{"url":"https://a.com","title":"A"}]}]}}`},
		}, cited},
		{"valyu", `"query":"q"`, routes{
			"POST /v1/deepresearch/tasks": {`{"deepresearch_id":"r1","status":"running"}`},
			"GET /v1/deepresearch/tasks/r1/status": {`{"status":"running"}`,
				`{"status":"completed","output":"R","sources":[{"title":"A","url":"https://a.com"}]}`},
		}, cited},
		{"linkup", `"q":"q","outputType":"sourcedAnswer"`, routes{
			"POST /v1/research": {`{"id":"r1","status":"pending"}`},
			"GET /v1/research/r1": {`{"status":"processing","output":null}`,
				`{"status":"completed","output":{"answer":"R","sources":[{"name":"A","url":"https://a.com"}]}}`},
		}, cited},
		{"perplexity", `"background":true,"effort":"high"`, routes{
			"POST /v1/agent": {`{"id":"r1","status":"queued"}`},
			"GET /v1/agent/r1": {`{"status":"in_progress"}`,
				`{"status":"completed","output":[{"type":"search_results","results":[{"title":"A","url":"https://a.com"}]},{"type":"message","content":[{"type":"output_text","text":"<think>plan</think>R"}]}]}`},
		}, cited},
		{"youcom", `"input":"q","background":true`, routes{
			"POST /v1/research": {`{"task_id":"r1","status":"queued"}`},
			"GET /v1/research/r1": {`{"status":"running","result":null}`,
				`{"status":"completed","result":{"output":{"content":"R","sources":[{"url":"https://a.com","title":"A"}]}}}`},
		}, cited},
		{"tinyfish", `"query":"q"`, routes{
			"POST /v1/automation/run-research-async": {`{"research_run_id":"r1","error":null}`},
			"GET /v1/research-run/r1": {`{"status":"RUNNING"}`,
				`{"status":"COMPLETED","deep_result":{"result":"R","citations":["https://a.com"],"termination_reason":"planner_done"}}`},
		}, []ami.Citation{{URL: "https://a.com"}}},
		{"brave", `"enable_research":true`, routes{
			"POST /res/v1/chat/completions": {braveResearchSSE},
		}, nil},
		{"jina", `"model":"jina-deepsearch-v1"`, routes{
			"POST /v1/chat/completions": {jinaSSE},
		}, cited},
	}
	if n := implementing[ami.Researcher](); len(cases) != n {
		t.Fatalf("%d research cases for %d researchers", len(cases), n)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := serveRoutes[ami.Researcher](t, tc.name, tc.wantCreate, tc.routes)
			rep, err := r.Research(context.Background(), ami.ResearchRequest{Query: "q"})
			if err != nil {
				t.Fatal(err)
			}

			wantID := "r1"
			if tc.name == "brave" || tc.name == "jina" { // synchronous streams, no task ID
				wantID = ""
			}

			if rep.ID != wantID || rep.Content != "R" || len(rep.Raw) == 0 {
				t.Errorf("got ID=%q Content=%q Raw=%d bytes, want %q, R, non-empty",
					rep.ID, rep.Content, len(rep.Raw), wantID)
			}

			if len(rep.Citations) != len(tc.want) || (len(tc.want) > 0 && rep.Citations[0] != tc.want[0]) {
				t.Errorf("citations = %+v, want %+v", rep.Citations, tc.want)
			}
		})
	}
}

func TestResearchPendingThenResume(t *testing.T) {
	fastPoll(t)
	c := serveRoutes[ami.Researcher](t, "exa", "", routes{
		"POST /agent/runs":   {`{"id":"r1","status":"queued"}`},
		"GET /agent/runs/r1": {`{"status":"running"}`},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := c.Research(ctx, ami.ResearchRequest{Query: "q"})
	var pending *ami.PendingError
	if !errors.As(err, &pending) || pending.ID != "r1" || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want *PendingError for r1 wrapping DeadlineExceeded", err)
	}

	// Resuming must poll the same task without starting a new one (no POST route).
	c = serveRoutes[ami.Researcher](t, "exa", "", routes{
		"GET /agent/runs/r1": {`{"status":"completed","output":{"text":"R"}}`},
	})

	rep, err := c.Research(context.Background(), ami.ResearchRequest{ResumeID: pending.ID})
	if err != nil || rep.Content != "R" {
		t.Fatalf("resume: rep=%+v err=%v, want Content R", rep, err)
	}
}

func TestTaskFailedTask(t *testing.T) {
	fastPoll(t)
	c := serveRoutes[ami.Researcher](t, "valyu", "", routes{
		"POST /v1/deepresearch/tasks":          {`{"deepresearch_id":"r1"}`},
		"GET /v1/deepresearch/tasks/r1/status": {`{"status":"failed","error":"out of sources"}`},
	})

	_, err := c.Research(context.Background(), ami.ResearchRequest{Query: "q"})
	var pending *ami.PendingError
	if err == nil || errors.As(err, &pending) || !strings.Contains(err.Error(), "out of sources") {
		t.Fatalf("err = %v, want a terminal failure with the provider's reason", err)
	}
}

func TestResearchRetriesTransientPollErrors(t *testing.T) {
	fastPoll(t)
	c := serveRoutes[ami.Researcher](t, "linkup", "", routes{
		"POST /v1/research": {`{"id":"r1"}`},
		"GET /v1/research/r1": {`503:{"error":"busy"}`, `429:{"error":"slow down"}`,
			`{"status":"completed","output":{"answer":"R","sources":[]}}`},
	})

	rep, err := c.Research(context.Background(), ami.ResearchRequest{Query: "q"})
	if err != nil || rep.Content != "R" {
		t.Fatalf("rep=%+v err=%v, want polling to survive 503 and 429", rep, err)
	}
}
