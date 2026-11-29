# Agent guide

Readability rules for all Go code in this repo. Tests follow the same rules, with the two exceptions under [Tests](#tests).

`go test ./...` checks the rules automatically: [internal/lint](internal/lint/lint_test.go) fails on any violation of the blank-line, size, nesting, line-length, doc-comment and file-layout rules, and prints the file and line. Missing blank lines can be fixed automatically; the rest need a person:

```bash
go test ./internal/lint -fix
```

The other rules below (errors, comments, what not to do) aren't checked, so follow them by hand.

## Size and shape

- **Functions stay under ~60 lines.** Split longer ones into named steps. For an async job, that's `start…`, `wait…` and `collect…`; see `firecrawl/crawl.go` or `parallel/research.go`.
- **Nesting stays at 3 levels or fewer.** Count `if`, `for`, `switch`, `select` and closures. When a stream parser needs state, make it a method on a small struct and wrap it with `httpx.Lazy`, as in `perplexity/stream.go`; don't nest closures.
- **Lines stay under ~120 columns** (counting a tab as 4). Once a literal or call gets long, put one field or argument per line:

  ```go
  res.Results = append(res.Results, ami.Result{
  	Title:   r.Title,
  	URL:     r.URL,
  	Snippet: r.Description,
  })
  ```

## Doc comments

Every exported name has a doc comment that starts with the name. Interface methods need one line, naming the endpoint when there is one:

```go
// Search implements ami.Searcher with POST /v1/search.
func (c *Client) Search(ctx context.Context, req ami.SearchRequest) (*ami.SearchResponse, error) {
```

## Errors

- **Check errors first and return early.** Don't put an `else` after a `return`.
- **One message format:** `provider: what failed: detail`, lowercase, with no trailing period. Wrap the cause with `%w`. Use the `httpx` helpers (`Failed`, `TaskFailed`) where one fits.

## Comments

- **Explain why, not what.** If the code already says what it does, leave the comment out.
- **Mark known limits** as `// shortcut: <the limit>, <when to upgrade>`, so they can be found later.

## Provider package layout

Each capability lives in the same file in every provider package, so a reader always knows where to look:

| File | Holds |
|---|---|
| `<provider>.go` | `Client`, `New`, `Search`, `Scrape` and their options |
| `answer.go` | `Answer` |
| `research.go` | `Research` |
| `stream.go` | `AnswerStream`, `ResearchStream` |
| `crawl.go` | `Crawl` |

## Tests

- **A fixture string may run past 120 columns.** That's a JSON response body in a raw string literal; keep it on one line rather than wrapping it.
- **A test's case table doesn't count toward the 60-line limit.** The logic after the table still does.

## Not rules

- **Don't add shared constants for status strings** like `"completed"`. Each provider has its own status words, used once in a local `switch`, and a shared constant would suggest they mean the same thing.
- **Anonymous request-body structs are fine.** Each is used once, right next to its call.

## Blank lines between statements

gofmt doesn't decide where blank lines go, so follow this rule by hand in all Go code, tests included. The style is often called *statement cuddling*; the [`wsl`](https://github.com/bombsimon/wsl) linter enforces a stricter version of it.

Keep related statements together, and separate unrelated ones with a blank line:

1. **After a multi-line statement, leave a blank line** before the next statement. Multi-line means a block (`if`, `for`, `switch`, `select`), a closure, or a literal or call that spans several lines.
2. **Before a block (`if`, `for`, `switch`, `select`), leave a blank line**, unless it's the first statement in its enclosing block, or it uses a variable assigned on the lines directly above it.

Two exceptions:

- An `if` stays directly under the statement whose result it checks, even when that statement spans several lines: `err = httpx.Poll(...)` followed by `if err != nil {`.
- `case` clauses in a `switch` or `select` stay together, with no blank lines between them.

```go
// No: blocks and the return run together
if a {
	return 1
}
if b {
	return 2
}
return 3

// Yes
if a {
	return 1
}

if b {
	return 2
}

return 3
```

```go
// Yes: the check stays with the call it checks
raw, err := c.hc.Do(ctx, "GET", url, nil, nil, &out)
if err != nil {
	return nil, err
}

// Yes: the loop fills the variable assigned right above it
res := &ami.SearchResponse{Raw: raw}
for _, r := range out.Results {
	res.Results = append(res.Results, toResult(r))
}

// No: the if has nothing to do with the line above it
mu.Unlock()
if code > 299 {
	return errStatus
}
```
