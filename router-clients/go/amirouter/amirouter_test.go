package amirouter_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/internal/httpx"
	"github.com/tbdsux/ami-sdk/router-clients/go/amirouter"
)

// fakeRouter answers each /v1 endpoint the way the real router does, and
// records the last request body.
func fakeRouter(t *testing.T, got *map[string]any) *amirouter.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/search", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"provider":"serper","attempts":[{"provider":"exa","error":"exa: HTTP 429"}],"results":[{"title":"Go","url":"https://go.dev","snippet":"The Go language"}]}`)
	})

	mux.HandleFunc("POST /v1/research", func(w http.ResponseWriter, r *http.Request) {
		if (*got)["stream"] == true { // a stream cut off before the done event
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"provider\":\"exa\",\"text\":\"Go was \"}\n\n")
			return
		}

		w.WriteHeader(http.StatusAccepted)
		fmt.Fprint(w, `{"provider":"exa","pending":true,"id":"job1"}`)
	})

	mux.HandleFunc("POST /v1/scrape", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprint(w, `{"attempts":[{"provider":"firecrawl","error":"firecrawl: HTTP 500"}],"error":"firecrawl: HTTP 500"}`)
	})

	mux.HandleFunc("POST /v1/answer", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"provider\":\"exa\",\"text\":\"Go was \"}\n\n")
		fmt.Fprint(w, `data: {"provider":"exa","text":"made at Google","citations":[{"url":"https://go.dev"}]}`+"\n\n")
		fmt.Fprint(w, "event: done\ndata: {\"provider\":\"exa\",\"error\":\"exa: connection reset\"}\n\n")
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" {
			http.Error(w, `{"error":"invalid API key"}`, http.StatusUnauthorized)
			return
		}

		*got = nil
		_ = json.NewDecoder(r.Body).Decode(got)
		mux.ServeHTTP(w, r)
	}))

	t.Cleanup(srv.Close)

	return amirouter.New(ami.Config{APIKey: "k", BaseURL: srv.URL})
}

func TestSearch(t *testing.T) {
	var got map[string]any
	c := fakeRouter(t, &got)

	res, err := c.Search(context.Background(), ami.SearchRequest{
		Query:   "go",
		Limit:   3,
		Options: &amirouter.Options{Provider: "serper"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if got["query"] != "go" || got["limit"] != 3.0 || got["provider"] != "serper" {
		t.Errorf("request body = %v", got)
	}

	want := ami.Result{Title: "Go", URL: "https://go.dev", Snippet: "The Go language"}
	if len(res.Results) != 1 || res.Results[0] != want {
		t.Errorf("results = %+v, want [%+v]", res.Results, want)
	}
}

func TestPendingResearch(t *testing.T) {
	var got map[string]any
	_, err := fakeRouter(t, &got).Research(context.Background(), ami.ResearchRequest{Query: "go"})

	var pending *ami.PendingError
	if !errors.As(err, &pending) || pending.ID != "job1" || pending.Provider != "exa" {
		t.Fatalf("err = %v, want a pending job1 at exa", err)
	}
}

func TestEveryProviderFailed(t *testing.T) {
	var got map[string]any
	_, err := fakeRouter(t, &got).Scrape(context.Background(), ami.ScrapeRequest{URL: "https://go.dev"})

	var apiErr *ami.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadGateway {
		t.Fatalf("err = %v, want HTTP 502", err)
	}
}

func TestAnswerStreamFailsPartway(t *testing.T) {
	var got map[string]any
	c := fakeRouter(t, &got)

	text, citations, _, err := httpx.Collect(c.AnswerStream(context.Background(), ami.AnswerRequest{Query: "go"}))
	if text != "Go was made at Google" || len(citations) != 1 {
		t.Errorf("text = %q, citations = %v", text, citations)
	}

	if err == nil || err.Error() != "amirouter: exa: connection reset" {
		t.Errorf("err = %v, want the done event's error", err)
	}

	if got["stream"] != true {
		t.Errorf("request body = %v, want stream: true", got)
	}
}

func TestResearchStreamCutOff(t *testing.T) {
	var got map[string]any
	c := fakeRouter(t, &got)

	text, _, _, err := httpx.Collect(c.ResearchStream(context.Background(), ami.ResearchRequest{Query: "go"}))
	if text != "Go was " || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("text = %q, err = %v; want the chunk, then io.ErrUnexpectedEOF", text, err)
	}
}

func TestBaseURLTrailingSlash(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/providers" {
			t.Errorf("path = %q, want /v1/providers", r.URL.Path)
		}

		fmt.Fprint(w, `{"search":["serper","exa"]}`)
	}))

	defer srv.Close()

	got, err := amirouter.New(ami.Config{APIKey: "k", BaseURL: srv.URL + "/"}).Providers(context.Background())
	if err != nil || len(got["search"]) != 2 {
		t.Fatalf("providers = %v, err = %v", got, err)
	}
}
