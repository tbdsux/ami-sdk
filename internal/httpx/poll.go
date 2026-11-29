package httpx

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	neturl "net/url"
	"time"

	ami "github.com/tbdsux/ami-sdk"
)

// PollInterval is the wait between status checks of a research task. Tests shorten it.
// shortcut: fixed interval, not configurable per call; add an option if someone needs faster polling.
var PollInterval = 5 * time.Second

// Poll calls check until it reports done or returns a terminal error. Network
// errors, 429 and 5xx are retried on the next tick, because the task keeps
// running at the provider. When ctx ends first, Poll returns *ami.PendingError
// with id so the caller can resume instead of paying for a new task.
func Poll(ctx context.Context, provider, id string, check func() (done bool, err error)) error {
	for {
		done, err := check()

		if ctx.Err() != nil {
			return &ami.PendingError{Provider: provider, ID: id, Err: ctx.Err()}
		}

		if err != nil && !transient(err) {
			return err
		}

		if err == nil && done {
			return nil
		}

		select {
		case <-ctx.Done():
			return &ami.PendingError{Provider: provider, ID: id, Err: ctx.Err()}
		case <-time.After(PollInterval):
		}
	}
}

// Dedupe drops citations whose URL already appeared, keeping the first.
func Dedupe(cs []ami.Citation) []ami.Citation {
	seen := map[string]bool{}
	out := cs[:0]
	for _, c := range cs {
		if !seen[c.URL] {
			seen[c.URL] = true
			out = append(out, c)
		}
	}

	return out
}

// TaskFailed reports a research task or crawl that ended without a result.
func TaskFailed(provider, id, status, reason string) error {
	return fmt.Errorf("%s: task %s %s: %s", provider, id, status, cmp.Or(reason, "no reason given"))
}

func transient(err error) bool {
	var apiErr *ami.APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode == http.StatusTooManyRequests || apiErr.StatusCode >= 500
	}

	var ue *neturl.Error
	return errors.As(err, &ue)
}
