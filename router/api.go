package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/security"
	ami "github.com/tbdsux/ami-sdk"
)

// apiRequest is the JSON body every /v1 endpoint takes. Each endpoint reads
// the fields that apply to it.
type apiRequest struct {
	Query string `json:"query"`
	URL   string `json:"url"`
	Limit int    `json:"limit"`
	// Provider skips routing and uses only this provider.
	Provider string `json:"provider"`
	// ResumeID collects a crawl or research job that returned pending earlier.
	ResumeID string `json:"resume_id"`
	Stream   bool   `json:"stream"`
	Raw      bool   `json:"raw"`
}

// apiResponse is the JSON body every /v1 endpoint returns.
type apiResponse struct {
	Provider  string          `json:"provider,omitempty"`
	Attempts  []attempt       `json:"attempts,omitempty"`
	Pending   bool            `json:"pending,omitzero"`
	ID        string          `json:"id,omitempty"`
	Results   []result        `json:"results,omitempty"`
	Content   string          `json:"content,omitempty"`
	Citations []citation      `json:"citations,omitempty"`
	Page      *page           `json:"page,omitempty"`
	Pages     []page          `json:"pages,omitempty"`
	Raw       json.RawMessage `json:"raw,omitempty"`
	Error     string          `json:"error,omitempty"`
}

// result has ami.Result's fields in the same order, so one converts to the other.
type result struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet,omitempty"`
	Content string `json:"content,omitempty"`
}

// citation has ami.Citation's fields in the same order.
type citation struct {
	Title string `json:"title,omitempty"`
	URL   string `json:"url"`
}

type page struct {
	URL     string `json:"url"`
	Title   string `json:"title,omitempty"`
	Content string `json:"content"`
}

// streamChunk is one server-sent event of a streamed answer or report.
type streamChunk struct {
	Provider  string          `json:"provider"`
	Text      string          `json:"text,omitempty"`
	Citations []citation      `json:"citations,omitempty"`
	ID        string          `json:"id,omitempty"`
	Raw       json.RawMessage `json:"raw,omitempty"`
}

func convert[T, U any](in []T, f func(T) U) []U {
	out := make([]U, 0, len(in))
	for _, v := range in {
		out = append(out, f(v))
	}

	return out
}

func toResult(r ami.Result) result       { return result(r) }
func toCitation(c ami.Citation) citation { return citation(c) }
func toPage(p ami.Page) page             { return page{URL: p.URL, Title: p.Title, Content: p.Content} }

// calls maps each capability to the SDK call that serves it.
var calls = map[string]func(ctx context.Context, client any, req apiRequest) (apiResponse, error){
	"search":   callSearch,
	"scrape":   callScrape,
	"crawl":    callCrawl,
	"answer":   callAnswer,
	"research": callResearch,
}

func callSearch(ctx context.Context, client any, req apiRequest) (apiResponse, error) {
	res, err := client.(ami.Searcher).Search(ctx, ami.SearchRequest{Query: req.Query, Limit: req.Limit})
	if err != nil {
		return apiResponse{}, err
	}

	return apiResponse{Results: convert(res.Results, toResult), Raw: res.Raw}, nil
}

func callScrape(ctx context.Context, client any, req apiRequest) (apiResponse, error) {
	p, err := client.(ami.Scraper).Scrape(ctx, ami.ScrapeRequest{URL: req.URL})
	if err != nil {
		return apiResponse{}, err
	}

	pg := toPage(*p)

	return apiResponse{Page: &pg, Raw: p.Raw}, nil
}

func callCrawl(ctx context.Context, client any, req apiRequest) (apiResponse, error) {
	res, err := client.(ami.Crawler).Crawl(ctx, ami.CrawlRequest{
		URL:      req.URL,
		Limit:    req.Limit,
		ResumeID: req.ResumeID,
	})
	if err != nil {
		return apiResponse{}, err
	}

	return apiResponse{ID: res.ID, Pages: convert(res.Pages, toPage), Raw: res.Raw}, nil
}

func callAnswer(ctx context.Context, client any, req apiRequest) (apiResponse, error) {
	a, err := client.(ami.Answerer).Answer(ctx, ami.AnswerRequest{Query: req.Query})
	if err != nil {
		return apiResponse{}, err
	}

	return apiResponse{Content: a.Content, Citations: convert(a.Citations, toCitation), Raw: a.Raw}, nil
}

func callResearch(ctx context.Context, client any, req apiRequest) (apiResponse, error) {
	r, err := client.(ami.Researcher).Research(ctx, ami.ResearchRequest{Query: req.Query, ResumeID: req.ResumeID})
	if err != nil {
		return apiResponse{}, err
	}

	return apiResponse{
		ID:        r.ID,
		Content:   r.Content,
		Citations: convert(r.Citations, toCitation),
		Raw:       r.Raw,
	}, nil
}

// validate returns what's wrong with req for capability, or "".
func validate(capability string, req apiRequest) string {
	long := capability == "crawl" || capability == "research"
	byURL := capability == "scrape" || capability == "crawl"
	switch {
	case req.ResumeID != "" && !long:
		return "resume_id works only with crawl and research"
	case req.ResumeID != "" && req.Provider == "":
		return "resume_id needs the provider that started the job"
	case req.Stream && capability != "answer" && capability != "research":
		return "stream works only with answer and research"
	case req.Limit < 0:
		return "limit can't be negative"
	case req.ResumeID != "":
		return ""
	case byURL && strings.TrimSpace(req.URL) == "":
		return "url is required"
	case !byURL && strings.TrimSpace(req.Query) == "":
		return "query is required"
	}

	return ""
}

// statusClientClosed is nginx's 499: the client went away before the reply.
const statusClientClosed = 499

// statusFor maps a routing error to the HTTP status the API returns.
func statusFor(err error) int {
	var pending *ami.PendingError
	switch {
	case err == nil:
		return http.StatusOK
	case errors.As(err, &pending):
		return http.StatusAccepted
	case errors.Is(err, errNoProvider):
		return http.StatusServiceUnavailable
	case errors.Is(err, context.Canceled):
		return statusClientClosed
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout
	}

	return http.StatusBadGateway
}

// apiCall is one /v1 request after its body is parsed and checked.
type apiCall struct {
	capability string
	req        apiRequest
	key        string // the API key's name, for the request log
}

// route runs c through the router with settings s and returns the response
// and its HTTP status. The dashboard playground uses it too.
func route(ctx context.Context, app core.App, s settings, c apiCall) (apiResponse, int) {
	cands, err := candidates(app, c.capability, c.req.Provider)
	if err != nil {
		return apiResponse{Error: err.Error()}, http.StatusInternalServerError
	}

	if c.req.Provider != "" && len(cands) == 0 {
		msg := fmt.Sprintf("provider %q isn't enabled for %s", c.req.Provider, c.capability)
		return apiResponse{Error: msg}, http.StatusBadRequest
	}

	ctx, cancel := context.WithTimeout(ctx, s.timeoutFor(c.capability))
	defer cancel()

	start := time.Now()
	res, served, failed, err := try(ctx, cands, s.Fallback, func(client any) (apiResponse, error) {
		return calls[c.capability](ctx, client, c.req)
	})

	status := statusFor(err)
	logRequest(app, c, served, status, time.Since(start), failed, err)

	return finish(res, served, failed, err, c.req.Raw), status
}

// finish fills the parts of the response that don't depend on the capability.
func finish(res apiResponse, served string, failed []attempt, err error, raw bool) apiResponse {
	res.Provider = served
	if !raw {
		res.Raw = nil
	}

	var pending *ami.PendingError
	switch {
	case errors.As(err, &pending):
		res.Pending, res.ID = true, pending.ID
		failed = nil // the job is fine, just not done
	case err != nil:
		res.Error = err.Error()
	}

	// Kept on success too, so a client can see which providers are failing.
	res.Attempts = failed

	return res
}

// handleAPI serves POST /v1/{capability}.
func handleAPI(e *core.RequestEvent) error {
	capability := e.Request.PathValue("capability")
	if calls[capability] == nil {
		return e.JSON(http.StatusNotFound, apiResponse{Error: "unknown endpoint " + capability})
	}

	var req apiRequest
	if err := json.NewDecoder(e.Request.Body).Decode(&req); err != nil {
		return e.JSON(http.StatusBadRequest, apiResponse{Error: "invalid JSON body: " + err.Error()})
	}

	if msg := validate(capability, req); msg != "" {
		return e.JSON(http.StatusBadRequest, apiResponse{Error: msg})
	}

	s, _ := loadSettings(e.App)
	extendDeadlines(e, s.timeoutFor(capability))

	key, _ := e.Get("keyName").(string)
	c := apiCall{capability: capability, req: req, key: key}
	if req.Stream {
		return streamAPI(e, s, c)
	}

	res, status := route(e.Request.Context(), e.App, s, c)

	return e.JSON(status, res)
}

// extendDeadlines lets a long crawl or research call outlive PocketBase's
// 5-minute server timeouts. The body is already read by now.
func extendDeadlines(e *core.RequestEvent, d time.Duration) {
	rc := http.NewResponseController(e.Response)
	end := time.Now().Add(d + time.Minute)
	// Errors only mean the writer can't set deadlines (as in tests), so the server's own apply.
	_ = rc.SetReadDeadline(end)
	_ = rc.SetWriteDeadline(end)
}

// streamAPI serves a streamed answer or research report as server-sent events.
// If every provider fails before sending anything, the client gets a plain
// JSON error with a real status instead of an event stream.
func streamAPI(e *core.RequestEvent, s settings, c apiCall) error {
	cands, err := candidates(e.App, c.capability, c.req.Provider)
	if err != nil {
		return e.JSON(http.StatusInternalServerError, apiResponse{Error: err.Error()})
	}

	cands = slices.DeleteFunc(cands, func(cd candidate) bool { return !streams(cd.client, c.capability) })
	if c.req.Provider != "" && len(cands) == 0 {
		msg := fmt.Sprintf("provider %q isn't enabled for %s or can't stream it", c.req.Provider, c.capability)
		return e.JSON(http.StatusBadRequest, apiResponse{Error: msg})
	}

	ctx, cancel := context.WithTimeout(e.Request.Context(), s.timeoutFor(c.capability))
	defer cancel()

	start, started := time.Now(), false
	served, failed, err := tryStream(ctx, cands, s.Fallback, openStream(ctx, c), func(p string, ch ami.Chunk) error {
		if !started {
			startStream(e)
			started = true
		}

		return sse(e, "", streamChunk{
			Provider:  p,
			Text:      ch.Text,
			Citations: convert(ch.Citations, toCitation),
			ID:        ch.ID,
			Raw:       rawIf(c.req.Raw, ch.Raw),
		})
	})

	status := statusFor(err)
	logRequest(e.App, c, served, status, time.Since(start), failed, err)

	if !started && err != nil {
		return e.JSON(status, finish(apiResponse{}, served, failed, err, false))
	}

	// A provider can finish without sending any text; the client still expects a stream.
	if !started {
		startStream(e)
	}

	return sse(e, "done", finish(apiResponse{}, served, failed, err, false))
}

func startStream(e *core.RequestEvent) {
	h := e.Response.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	e.Response.WriteHeader(http.StatusOK)
}

// openStream returns the function that opens a provider's stream for c.
func openStream(ctx context.Context, c apiCall) func(client any) iter.Seq2[ami.Chunk, error] {
	return func(client any) iter.Seq2[ami.Chunk, error] {
		if c.capability == "answer" {
			return client.(ami.AnswerStreamer).AnswerStream(ctx, ami.AnswerRequest{Query: c.req.Query})
		}

		rr := ami.ResearchRequest{Query: c.req.Query, ResumeID: c.req.ResumeID}

		return client.(ami.ResearchStreamer).ResearchStream(ctx, rr)
	}
}

func rawIf(keep bool, raw json.RawMessage) json.RawMessage {
	if keep {
		return raw
	}

	return nil
}

// sse writes one server-sent event and flushes it.
func sse(e *core.RequestEvent, event string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}

	if event != "" {
		if _, err := fmt.Fprintf(e.Response, "event: %s\n", event); err != nil {
			return err
		}
	}

	if _, err := fmt.Fprintf(e.Response, "data: %s\n\n", b); err != nil {
		return err
	}

	return e.Flush()
}

// logRequest saves one routed call for the dashboard. A failed save is only
// logged, so the stats can never break the API.
func logRequest(app core.App, c apiCall, served string, status int, took time.Duration, failed []attempt, err error) {
	col, ferr := app.FindCachedCollectionByNameOrId("requests")
	if ferr != nil {
		app.Logger().Warn("ami: find requests collection", "error", ferr)
		return
	}

	// Charge a failed request to the last provider tried, so the stats show who is failing.
	if served == "" && len(failed) > 0 {
		served = failed[len(failed)-1].Provider
	}

	// The last failure only counts as a failover if the router moved on from it.
	failovers := len(failed)
	if err != nil {
		failovers = max(failovers-1, 0)
	}

	r := core.NewRecord(col)
	r.Set("capability", c.capability)
	r.Set("provider", served)
	// A pending job is running fine at the provider, so it isn't a failure.
	r.Set("ok", err == nil || status == http.StatusAccepted)
	r.Set("status", status)
	r.Set("duration_ms", took.Milliseconds())
	r.Set("failovers", failovers)
	r.Set("key", c.key)

	if err != nil {
		r.Set("error", truncate(err.Error(), 1000))
	}

	if err := app.Save(r); err != nil {
		app.Logger().Warn("ami: save request log", "error", err)
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}

	return s[:n] + "..."
}

// hashKey is how API keys are stored, so a leaked database doesn't leak working keys.
func hashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// newKey returns a fresh router API key.
func newKey() string {
	return "ami_" + security.RandomString(40)
}

// requireKey checks the router API key sent as "Authorization: Bearer <key>".
// The scheme is case-insensitive (RFC 7235), so "bearer" works too.
func requireKey(e *core.RequestEvent) error {
	scheme, key, _ := strings.Cut(e.Request.Header.Get("Authorization"), " ")
	key = strings.TrimSpace(key)
	if !strings.EqualFold(scheme, "Bearer") || key == "" {
		return e.JSON(http.StatusUnauthorized, apiResponse{Error: "missing API key: send Authorization: Bearer <key>"})
	}

	rec, err := e.App.FindFirstRecordByData("api_keys", "hash", hashKey(key))
	if err != nil {
		return e.JSON(http.StatusUnauthorized, apiResponse{Error: "invalid API key"})
	}

	e.Set("keyName", rec.GetString("name"))

	return e.Next()
}

// handleProviders serves GET /v1/providers: the routing order for each capability.
func handleProviders(e *core.RequestEvent) error {
	out := map[string][]string{}
	for _, c := range capabilities {
		cands, err := candidates(e.App, c, "")
		if err != nil {
			return e.JSON(http.StatusInternalServerError, apiResponse{Error: err.Error()})
		}

		out[c] = convert(cands, func(cd candidate) string { return cd.name })
	}

	return e.JSON(http.StatusOK, out)
}
