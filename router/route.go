package main

import (
	"context"
	"errors"
	"fmt"
	"iter"

	ami "github.com/tbdsux/ami-sdk"
)

// candidate is a provider client that can serve the current request.
type candidate struct {
	name   string
	client any
}

// attempt is a provider that failed while the router looked for one that works.
type attempt struct {
	Provider string `json:"provider"`
	Error    string `json:"error"`
}

// errNoProvider means no enabled provider supports the capability.
var errNoProvider = errors.New("no enabled provider for this request; add one in the dashboard")

// try calls each candidate in priority order and returns the first success.
// It stops at the first failure when fallback is off, when ctx is done, or
// when a job is still running at the provider, since starting it again
// somewhere else would pay for it twice.
func try[T any](
	ctx context.Context,
	cands []candidate,
	fallback bool,
	call func(client any) (T, error),
) (res T, served string, failed []attempt, err error) {
	for _, c := range cands {
		res, err = call(c.client)
		if err == nil {
			return res, c.name, failed, nil
		}

		failed = append(failed, attempt{Provider: c.name, Error: err.Error()})
		if stop(ctx, err, fallback) {
			return res, c.name, failed, err
		}
	}

	if len(cands) == 0 {
		return res, "", nil, errNoProvider
	}

	return res, "", failed, fmt.Errorf("all %d providers failed: %w", len(cands), err)
}

// stop reports whether the router should give up instead of trying the next provider.
func stop(ctx context.Context, err error, fallback bool) bool {
	var pending *ami.PendingError
	return !fallback || ctx.Err() != nil || errors.As(err, &pending)
}

// tryStream opens each candidate's stream in priority order and passes its
// chunks to emit. It falls back to the next provider only while nothing has
// been sent, since the client can't take back text it already received.
func tryStream(
	ctx context.Context,
	cands []candidate,
	fallback bool,
	open func(client any) iter.Seq2[ami.Chunk, error],
	emit func(provider string, ch ami.Chunk) error,
) (served string, failed []attempt, err error) {
	for _, c := range cands {
		var sent bool
		sent, err = drain(open(c.client), func(ch ami.Chunk) error { return emit(c.name, ch) })
		if err == nil {
			return c.name, failed, nil
		}

		failed = append(failed, attempt{Provider: c.name, Error: err.Error()})
		if sent || stop(ctx, err, fallback) {
			return c.name, failed, err
		}
	}

	if len(cands) == 0 {
		return "", nil, errNoProvider
	}

	return "", failed, fmt.Errorf("all %d providers failed: %w", len(cands), err)
}

// drain passes every chunk of seq to emit and reports whether any was sent.
func drain(seq iter.Seq2[ami.Chunk, error], emit func(ami.Chunk) error) (sent bool, err error) {
	for ch, err := range seq {
		if err != nil {
			return sent, err
		}

		if err := emit(ch); err != nil {
			return true, err
		}

		sent = true
	}

	return sent, nil
}
