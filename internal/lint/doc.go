// Package lint checks this repo's readability rules (see AGENTS.md) as an
// ordinary test, so `go test ./...` reports any violation:
//
//	go test ./internal/lint        # check
//	go test ./internal/lint -fix   # also insert missing blank lines
//
// Only blank lines are fixed automatically; the other rules need judgement.
package lint
