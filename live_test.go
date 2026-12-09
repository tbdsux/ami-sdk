// Live tests call the real APIs and spend credits, so they only run with AMI_LIVE=1:
//
//	AMI_LIVE=1 EXA_API_KEY=... TAVILY_API_KEY=... go test -run Live -v .
//
// Research runs cost more and take minutes, so they also need AMI_LIVE_RESEARCH=1
// and use each provider's cheapest setting. A provider is skipped unless every
// one of its environment variables is set.
package ami_test

import (
	"cmp"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	ami "github.com/tbdsux/ami-sdk"
	"github.com/tbdsux/ami-sdk/brave"
	"github.com/tbdsux/ami-sdk/brightdata"
	"github.com/tbdsux/ami-sdk/browserbase"
	"github.com/tbdsux/ami-sdk/cloudflare"
	"github.com/tbdsux/ami-sdk/deepseek"
	"github.com/tbdsux/ami-sdk/exa"
	"github.com/tbdsux/ami-sdk/firecrawl"
	"github.com/tbdsux/ami-sdk/jina"
	"github.com/tbdsux/ami-sdk/linkup"
	"github.com/tbdsux/ami-sdk/olostep"
	"github.com/tbdsux/ami-sdk/parallel"
	"github.com/tbdsux/ami-sdk/perplexity"
	"github.com/tbdsux/ami-sdk/searxng"
	"github.com/tbdsux/ami-sdk/serpapi"
	"github.com/tbdsux/ami-sdk/serper"
	"github.com/tbdsux/ami-sdk/spider"
	"github.com/tbdsux/ami-sdk/tavily"
	"github.com/tbdsux/ami-sdk/tinyfish"
	"github.com/tbdsux/ami-sdk/valyu"
	"github.com/tbdsux/ami-sdk/youcom"
)

// liveProvider builds a client from environment variables.
type liveProvider struct {
	name string
	env  []string
	new  func(v []string) any // v holds the env values in order
}

var live = []liveProvider{
	{"exa", []string{"EXA_API_KEY"}, func(v []string) any { return exa.New(ami.Config{APIKey: v[0]}) }},
	{"tavily", []string{"TAVILY_API_KEY"}, func(v []string) any { return tavily.New(ami.Config{APIKey: v[0]}) }},
	{"parallel", []string{"PARALLEL_API_KEY"}, func(v []string) any { return parallel.New(ami.Config{APIKey: v[0]}) }},
	{"linkup", []string{"LINKUP_API_KEY"}, func(v []string) any { return linkup.New(ami.Config{APIKey: v[0]}) }},
	{"olostep", []string{"OLOSTEP_API_KEY"}, func(v []string) any { return olostep.New(ami.Config{APIKey: v[0]}) }},
	{"tinyfish", []string{"TINYFISH_API_KEY"}, func(v []string) any { return tinyfish.New(ami.Config{APIKey: v[0]}) }},
	{"browserbase", []string{"BROWSERBASE_API_KEY"},
		func(v []string) any { return browserbase.New(ami.Config{APIKey: v[0]}) }},
	{"firecrawl", []string{"FIRECRAWL_API_KEY"},
		func(v []string) any { return firecrawl.New(ami.Config{APIKey: v[0]}) }},
	{"valyu", []string{"VALYU_API_KEY"}, func(v []string) any { return valyu.New(ami.Config{APIKey: v[0]}) }},
	{"youcom", []string{"YDC_API_KEY"}, func(v []string) any { return youcom.New(ami.Config{APIKey: v[0]}) }},
	{"serper", []string{"SERPER_API_KEY"}, func(v []string) any { return serper.New(ami.Config{APIKey: v[0]}) }},
	{"jina", []string{"JINA_API_KEY"}, func(v []string) any { return jina.New(ami.Config{APIKey: v[0]}) }},
	{"spider", []string{"SPIDER_API_KEY"}, func(v []string) any { return spider.New(ami.Config{APIKey: v[0]}) }},
	{"brave", []string{"BRAVE_API_KEY"}, func(v []string) any { return brave.New(ami.Config{APIKey: v[0]}) }},
	{"perplexity", []string{"PERPLEXITY_API_KEY"},
		func(v []string) any { return perplexity.New(ami.Config{APIKey: v[0]}) }},
	{"serpapi", []string{"SERPAPI_API_KEY"}, func(v []string) any { return serpapi.New(ami.Config{APIKey: v[0]}) }},
	{"searxng", []string{"SEARXNG_URL"}, func(v []string) any { return searxng.New(ami.Config{BaseURL: v[0]}) }},
	{"deepseek", []string{"DEEPSEEK_API_KEY"},
		func(v []string) any { return deepseek.New(ami.Config{APIKey: v[0]}) }},
	{"cloudflare", []string{"CLOUDFLARE_ACCOUNT_ID", "CLOUDFLARE_API_TOKEN"},
		func(v []string) any {
			return cloudflare.New(cloudflare.Config{AccountID: v[0], APIToken: v[1]})
		}},
	{"brightdata", []string{"BRIGHTDATA_API_KEY", "BRIGHTDATA_SERP_ZONE", "BRIGHTDATA_UNLOCKER_ZONE"},
		func(v []string) any {
			return brightdata.New(brightdata.Config{APIKey: v[0], SerpZone: v[1], UnlockerZone: v[2]})
		}},
}

// cheapResearch keeps live research runs on each provider's lowest tier.
var cheapResearch = map[string]any{
	"exa":        &exa.ResearchOptions{Effort: "minimal"},
	"tavily":     &tavily.ResearchOptions{Model: "mini", OutputLength: "short"},
	"parallel":   &parallel.ResearchOptions{Processor: "lite"},
	"valyu":      &valyu.ResearchOptions{Mode: "instant"},
	"linkup":     &linkup.ResearchOptions{ReasoningDepth: "S"},
	"perplexity": &perplexity.ResearchOptions{Effort: "low"},
	"youcom":     &youcom.ResearchOptions{ResearchEffort: "lite"},
	"tinyfish":   &tinyfish.ResearchOptions{Mode: "deep"}, // no cheaper tier: $2 per run
	"brave":      &brave.ResearchOptions{MaxIterations: 1, MaxSeconds: 60},
	"jina":       &jina.ResearchOptions{ReasoningEffort: "low"},
}

const liveLimit = 3

func TestLive(t *testing.T) {
	// These run without AMI_LIVE so a provider missing from the tables is caught by plain go test.
	if len(live) != len(providers) {
		t.Fatalf("%d live entries for %d providers", len(live), len(providers))
	}

	if n := implementing[ami.Researcher](); len(cheapResearch) != n {
		t.Fatalf("%d cheapResearch entries for %d researchers", len(cheapResearch), n)
	}

	// An env gate instead of a build tag keeps the file visible to gopls and go vet.
	if os.Getenv("AMI_LIVE") != "1" {
		t.Skip("set AMI_LIVE=1 to call the real APIs")
	}

	research := os.Getenv("AMI_LIVE_RESEARCH") // "1" runs Research, "stream" runs ResearchStream where offered
	crawl := os.Getenv("AMI_LIVE_CRAWL") == "1"
	for _, p := range live {
		t.Run(p.name, func(t *testing.T) { runLive(t, p, research, crawl) })
	}
}

// runLive runs every live check p's client supports. It skips p unless all its env vars are set.
func runLive(t *testing.T, p liveProvider, research string, crawl bool) {
	var vals []string
	for _, e := range p.env {
		v := os.Getenv(e)
		if v == "" {
			t.Skipf("%s not set", e)
		}

		vals = append(vals, v)
	}

	t.Parallel()
	c := p.new(vals)
	if s, ok := c.(ami.Searcher); ok {
		t.Run("search", func(t *testing.T) { liveSearch(t, s) })
	}

	if s, ok := c.(ami.Scraper); ok {
		t.Run("scrape", func(t *testing.T) { liveScrape(t, s) })
	}

	if a, ok := c.(ami.Answerer); ok {
		t.Run("answer", func(t *testing.T) { liveAnswer(t, a) })
	}

	if a, ok := c.(ami.AnswerStreamer); ok {
		t.Run("answer_stream", func(t *testing.T) { liveAnswerStream(t, a) })
	}

	opts := cheapResearch[p.name]
	if s, ok := c.(ami.ResearchStreamer); ok && research == "stream" {
		t.Run("research_stream", func(t *testing.T) { liveResearchStream(t, s, opts) })
	} else if r, ok := c.(ami.Researcher); ok && research != "" {
		t.Run("research", func(t *testing.T) { liveResearch(t, r, opts) })
	}

	if cr, ok := c.(ami.Crawler); ok && crawl {
		t.Run("crawl", func(t *testing.T) { liveCrawl(t, cr) })
	}
}

func liveSearch(t *testing.T, s ami.Searcher) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	res, err := s.Search(ctx, ami.SearchRequest{Query: "golang generics tutorial", Limit: liveLimit})
	if err != nil {
		t.Fatal(err)
	}

	if len(res.Results) == 0 {
		t.Fatalf("no results; raw: %.500s", res.Raw)
	}

	if len(res.Results) > liveLimit {
		t.Errorf("got %d results, want at most %d (Limit not sent?)", len(res.Results), liveLimit)
	}

	r := res.Results[0]
	if r.URL == "" {
		t.Errorf("first result has no URL, field mapping is off; raw: %.500s", res.Raw)
	}

	// Empty Title/Snippet can be legit (some APIs omit them by default), so log instead of failing.
	t.Logf("%d results; first: title=%q url=%q snippet=%d chars content=%d chars",
		len(res.Results), r.Title, r.URL, len(r.Snippet), len(r.Content))
}

func liveScrape(t *testing.T, s ami.Scraper) {
	// Bright Data's unlocker can take ~150 s.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	page, err := s.Scrape(ctx, ami.ScrapeRequest{URL: "https://example.com"})
	if err != nil {
		t.Fatal(err)
	}

	if page.Content == "" {
		t.Errorf("empty Content, field mapping is off; raw: %.500s", page.Raw)
	}

	t.Logf("url=%q title=%q content=%d chars", page.URL, page.Title, len(page.Content))
}

func liveResearch(t *testing.T, r ami.Researcher, opts any) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	rep, err := r.Research(ctx, ami.ResearchRequest{Query: "What changed in the latest Go release?", Options: opts})
	var pending *ami.PendingError
	if errors.As(err, &pending) {
		t.Fatalf("still running after 30 min; resume with ResumeID %q", pending.ID)
	}

	if err != nil {
		t.Fatal(err)
	}

	if rep.Content == "" {
		t.Errorf("empty Content, field mapping is off; raw: %.500s", rep.Raw)
	}

	t.Logf("id=%q content=%d chars citations=%d", rep.ID, len(rep.Content), len(rep.Citations))
}

func liveAnswer(t *testing.T, a ami.Answerer) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	ans, err := a.Answer(ctx, ami.AnswerRequest{Query: "Who created the Go programming language?"})
	if err != nil {
		t.Fatal(err)
	}

	if ans.Content == "" {
		t.Errorf("empty Content, field mapping is off; raw: %.500s", ans.Raw)
	}

	t.Logf("content=%d chars citations=%d", len(ans.Content), len(ans.Citations))
}

func liveAnswerStream(t *testing.T, a ami.AnswerStreamer) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	chunks, text, citations := 0, 0, 0
	for ch, err := range a.AnswerStream(ctx, ami.AnswerRequest{Query: "Who created the Go programming language?"}) {
		if err != nil {
			t.Fatal(err)
		}

		chunks++
		text += len(ch.Text)
		citations += len(ch.Citations)
	}

	if text == 0 {
		t.Errorf("no text in %d chunks, event mapping is off", chunks)
	}

	t.Logf("chunks=%d text=%d chars citations=%d", chunks, text, citations)
}

func liveResearchStream(t *testing.T, s ami.ResearchStreamer, opts any) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	chunks, text, citations, id := 0, 0, 0, ""
	req := ami.ResearchRequest{Query: "What changed in the latest Go release?", Options: opts}
	for ch, err := range s.ResearchStream(ctx, req) {
		if err != nil {
			t.Fatalf("after %d chunks (task ID %q): %v", chunks, id, err)
		}

		chunks++
		text += len(ch.Text)
		citations += len(ch.Citations)
		id = cmp.Or(ch.ID, id)
	}

	if text == 0 {
		t.Errorf("no text in %d chunks, event mapping is off", chunks)
	}

	t.Logf("id=%q chunks=%d text=%d chars citations=%d", id, chunks, text, citations)
}

func liveCrawl(t *testing.T, c ami.Crawler) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	res, err := c.Crawl(ctx, ami.CrawlRequest{URL: "https://go.dev/doc/", Limit: 3})
	if err != nil {
		t.Fatal(err)
	}

	if len(res.Pages) == 0 || res.Pages[0].Content == "" {
		t.Fatalf("got %d pages (first empty?), field mapping is off; raw: %.500s", len(res.Pages), res.Raw)
	}

	if len(res.Pages) > 3 {
		t.Errorf("got %d pages, want at most 3 (Limit not sent?)", len(res.Pages))
	}

	t.Logf("id=%q pages=%d first=%q (%d chars)", res.ID, len(res.Pages), res.Pages[0].URL, len(res.Pages[0].Content))
}
