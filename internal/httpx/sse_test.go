package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	ami "github.com/tbdsux/ami-sdk"
)

func TestReadEvents(t *testing.T) {
	stream := ": keep-alive\r\n" +
		"event: delta\r\nid: 1\r\ndata: {\"a\":1}\r\n\r\n" +
		"data: line one\ndata: line two\n\n" +
		"{\"ndjson\":true}\n" +
		"data: last without blank line"

	var got []Event
	for ev, err := range readEvents(strings.NewReader(stream)) {
		if err != nil {
			t.Fatal(err)
		}

		got = append(got, ev)
	}

	want := []Event{
		{Name: "delta", ID: "1", Data: []byte(`{"a":1}`)},
		{Data: []byte("line one\nline two")},
		{Data: []byte(`{"ndjson":true}`)},
		{Data: []byte("last without blank line")},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d events %q, want %d", len(got), got, len(want))
	}

	for i := range want {
		if got[i].Name != want[i].Name || got[i].ID != want[i].ID || string(got[i].Data) != string(want[i].Data) {
			t.Errorf("event %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestStreamStopsAtDoneAndClosesOnBreak(t *testing.T) {
	closed := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "text/event-stream" {
			t.Errorf("Accept = %q", r.Header.Get("Accept"))
		}

		w.Write([]byte("data: 1\n\ndata: 2\n\n"))
		w.(http.Flusher).Flush()

		if r.URL.Path == "/done" {
			w.Write([]byte("data: [DONE]\n\ndata: never\n\n"))
			return
		}

		<-r.Context().Done() // the client hung up
		close(closed)
	}))

	defer srv.Close()
	c := &Client{Provider: "test", HTTP: srv.Client()}

	var n int
	for _, err := range c.Stream(context.Background(), "GET", srv.URL+"/done", nil, nil) {
		if err != nil {
			t.Fatal(err)
		}

		n++
	}

	if n != 2 {
		t.Fatalf("got %d events before [DONE], want 2", n)
	}

	for _, err := range c.Stream(context.Background(), "GET", srv.URL+"/hang", nil, nil) {
		if err != nil {
			t.Fatal(err)
		}

		break
	}

	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("breaking out of the loop did not close the connection")
	}
}

func TestStreamAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"slow down"}`, http.StatusTooManyRequests)
	}))

	defer srv.Close()
	c := &Client{Provider: "test", HTTP: srv.Client()}
	for _, err := range c.Stream(context.Background(), "POST", srv.URL, nil, map[string]string{"q": "x"}) {
		var apiErr *ami.APIError
		if err == nil || !errors.As(err, &apiErr) || apiErr.StatusCode != 429 {
			t.Fatalf("err = %v, want *APIError 429", err)
		}

		return
	}

	t.Fatal("stream yielded nothing, want an error")
}
