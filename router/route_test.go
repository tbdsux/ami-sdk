package main

import (
	"context"
	"errors"
	"iter"
	"strings"
	"testing"

	ami "github.com/tbdsux/ami-sdk"
)

// fake is a provider call that returns out or err.
type fake struct {
	out string
	err error
}

func callFake(client any) (string, error) {
	f := client.(fake)
	return f.out, f.err
}

func TestTry(t *testing.T) {
	boom := errors.New("boom")
	pending := &ami.PendingError{Provider: "a", ID: "job1", Err: context.DeadlineExceeded}
	ok, bad := fake{out: "ok"}, fake{err: boom}
	cases := []struct {
		name     string
		cands    []candidate
		fallback bool
		served   string
		failed   int
		err      error
	}{
		{"first works", []candidate{{"a", ok}, {"b", ok}}, true, "a", 0, nil},
		{"falls back", []candidate{{"a", bad}, {"b", ok}}, true, "b", 1, nil},
		{"fallback off", []candidate{{"a", bad}, {"b", ok}}, false, "a", 1, boom},
		{"pending job stops", []candidate{{"a", fake{err: pending}}, {"b", ok}}, true, "a", 1, pending},
		{"all fail", []candidate{{"a", bad}, {"b", bad}}, true, "", 2, boom},
		{"no providers", nil, true, "", 0, errNoProvider},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, served, failed, err := try(context.Background(), c.cands, c.fallback, callFake)
			if served != c.served || len(failed) != c.failed || !errors.Is(err, c.err) {
				t.Errorf("got %q, %d failed, %v; want %q, %d failed, %v",
					served, len(failed), err, c.served, c.failed, c.err)
			}
		})
	}
}

// fakeStream yields texts, then err if set.
type fakeStream struct {
	texts []string
	err   error
}

func (f fakeStream) seq() iter.Seq2[ami.Chunk, error] {
	return func(yield func(ami.Chunk, error) bool) {
		for _, s := range f.texts {
			if !yield(ami.Chunk{Text: s}, nil) {
				return
			}
		}

		if f.err != nil {
			yield(ami.Chunk{}, f.err)
		}
	}
}

func TestTryStream(t *testing.T) {
	boom := errors.New("boom")
	hi := fakeStream{texts: []string{"hi"}}
	sentThenBoom := fakeStream{texts: []string{"x"}, err: boom}
	cases := []struct {
		name  string
		cands []candidate
		want  string
		err   error
	}{
		{"falls back before the first chunk", []candidate{{"a", fakeStream{err: boom}}, {"b", hi}}, "b:hi", nil},
		{"keeps the provider once text is sent", []candidate{{"a", sentThenBoom}, {"b", hi}}, "a:x", boom},
	}

	open := func(client any) iter.Seq2[ami.Chunk, error] { return client.(fakeStream).seq() }
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got strings.Builder
			_, _, err := tryStream(context.Background(), c.cands, true, open, func(p string, ch ami.Chunk) error {
				got.WriteString(p + ":" + ch.Text)
				return nil
			})
			if got.String() != c.want || !errors.Is(err, c.err) {
				t.Errorf("got %q, %v; want %q, %v", got.String(), err, c.want, c.err)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		capability string
		req        apiRequest
		want       string
	}{
		{"search", apiRequest{Query: "go"}, ""},
		{"search", apiRequest{}, "query is required"},
		{"scrape", apiRequest{Query: "go"}, "url is required"},
		{"search", apiRequest{Query: "go", ResumeID: "j"}, "resume_id works only with crawl and research"},
		{"research", apiRequest{ResumeID: "j"}, "resume_id needs the provider that started the job"},
		{"research", apiRequest{ResumeID: "j", Provider: "exa"}, ""},
		{"search", apiRequest{Query: "go", Stream: true}, "stream works only with answer and research"},
	}

	for _, c := range cases {
		if got := validate(c.capability, c.req); got != c.want {
			t.Errorf("validate(%s, %+v) = %q, want %q", c.capability, c.req, got, c.want)
		}
	}
}
