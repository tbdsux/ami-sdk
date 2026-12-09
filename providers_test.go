package ami_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

type provider struct {
	new        func(cfg ami.Config) any // returns an ami.Searcher, ami.Scraper, or both
	authHeader string                   // "" when auth is not a header
	authValue  string
}

// implementing counts providers whose client satisfies T, so none is left without a test case.
func implementing[T any]() int {
	n := 0
	for _, p := range providers {
		if _, ok := p.new(ami.Config{BaseURL: "http://unused"}).(T); ok {
			n++
		}
	}

	return n
}

var providers = map[string]provider{
	"exa":         {func(c ami.Config) any { return exa.New(c) }, "x-api-key", "k"},
	"tavily":      {func(c ami.Config) any { return tavily.New(c) }, "Authorization", "Bearer k"},
	"parallel":    {func(c ami.Config) any { return parallel.New(c) }, "x-api-key", "k"},
	"linkup":      {func(c ami.Config) any { return linkup.New(c) }, "Authorization", "Bearer k"},
	"olostep":     {func(c ami.Config) any { return olostep.New(c) }, "Authorization", "Bearer k"},
	"tinyfish":    {func(c ami.Config) any { return tinyfish.New(c) }, "X-API-Key", "k"},
	"browserbase": {func(c ami.Config) any { return browserbase.New(c) }, "X-BB-API-Key", "k"},
	"firecrawl":   {func(c ami.Config) any { return firecrawl.New(c) }, "Authorization", "Bearer k"},
	"valyu":       {func(c ami.Config) any { return valyu.New(c) }, "X-API-Key", "k"},
	"youcom":      {func(c ami.Config) any { return youcom.New(c) }, "X-API-Key", "k"},
	"serper":      {func(c ami.Config) any { return serper.New(c) }, "X-API-KEY", "k"},
	"jina":        {func(c ami.Config) any { return jina.New(c) }, "Authorization", "Bearer k"},
	"spider":      {func(c ami.Config) any { return spider.New(c) }, "Authorization", "Bearer k"},
	"brave":       {func(c ami.Config) any { return brave.New(c) }, "X-Subscription-Token", "k"},
	"perplexity":  {func(c ami.Config) any { return perplexity.New(c) }, "Authorization", "Bearer k"},
	"serpapi":     {func(c ami.Config) any { return serpapi.New(c) }, "", ""}, // key is a query param
	"searxng":     {func(c ami.Config) any { return searxng.New(c) }, "", ""},
	"deepseek":    {func(c ami.Config) any { return deepseek.New(c) }, "Authorization", "Bearer k"},
	"cloudflare": {func(c ami.Config) any {
		return cloudflare.New(cloudflare.Config{AccountID: "acct", APIToken: c.APIKey, BaseURL: c.BaseURL})
	}, "Authorization", "Bearer k"},
	"brightdata": {func(c ami.Config) any {
		return brightdata.New(brightdata.Config{
			APIKey:       c.APIKey,
			SerpZone:     "serp",
			UnlockerZone: "unlocker",
			BaseURL:      c.BaseURL,
		})
	}, "Authorization", "Bearer k"},
}

type call struct {
	provider string
	method   string
	path     string
	wantReq  string // substring of "<request URI> <body>"
	resp     string
}

// serve checks method, path, auth and request content, replies with c.resp,
// and returns the provider's client as T.
func serve[T any](t *testing.T, c call) T {
	t.Helper()
	p := providers[c.provider]
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		if r.Method != c.method || r.URL.Path != c.path {
			t.Errorf("got %s %s, want %s %s", r.Method, r.URL.Path, c.method, c.path)
		}

		if got := r.Header.Get(p.authHeader); p.authHeader != "" && got != p.authValue {
			t.Errorf("%s header = %q, want %q", p.authHeader, got, p.authValue)
		}

		if req := r.URL.RequestURI() + " " + string(body); !strings.Contains(req, c.wantReq) {
			t.Errorf("request %q does not contain %q", req, c.wantReq)
		}

		w.Write([]byte(c.resp))
	}))

	t.Cleanup(srv.Close)
	v, ok := p.new(ami.Config{APIKey: "k", BaseURL: srv.URL}).(T)
	if !ok {
		t.Fatalf("%s client does not implement %T", c.provider, (*T)(nil))
	}

	return v
}

var want = ami.Result{Title: "T", URL: "https://a.com", Snippet: "S", Content: "C"}

func TestSearch(t *testing.T) {
	cases := []struct {
		call
		want  ami.Result
		wantN int
	}{
		{call{"exa", "POST", "/search", `"numResults":3`,
			`{"results":[{"title":"T","url":"https://a.com","highlights":["S"],"text":"C"}]}`}, want, 1},
		{call{"tavily", "POST", "/search", `"max_results":3`,
			`{"results":[{"title":"T","url":"https://a.com","content":"S","raw_content":"C"}]}`}, want, 1},
		{call{"parallel", "POST", "/v1/search", `"advanced_settings":{"max_results":3}`,
			`{"results":[{"url":"https://a.com","title":"T","excerpts":["S"]}]}`}, ami.Result{Title: "T", URL: "https://a.com", Snippet: "S"}, 1},
		{call{"linkup", "POST", "/v1/search", `"maxResults":3`,
			`{"results":[{"type":"text","name":"T","url":"https://a.com","content":"S"},{"type":"image","name":"i","url":"https://i.png"}]}`},
			ami.Result{Title: "T", URL: "https://a.com", Snippet: "S"}, 1},
		{call{"olostep", "POST", "/v1/searches", `"limit":3`,
			`{"result":{"links":[{"url":"https://a.com","title":"T","description":"S","markdown_content":"C"}]}}`}, want, 1},
		{call{"tinyfish", "GET", "/", `query=golang`,
			`{"results":[{"title":"T","url":"https://a.com","snippet":"S"},{"url":"b"},{"url":"c"},{"url":"d"}]}`},
			ami.Result{Title: "T", URL: "https://a.com", Snippet: "S"}, 3},
		{call{"browserbase", "POST", "/v1/search", `"numResults":3`,
			`{"results":[{"url":"https://a.com","title":"T","excerpts":["S"]}]}`}, ami.Result{Title: "T", URL: "https://a.com", Snippet: "S"}, 1},
		{call{"firecrawl", "POST", "/v2/search", `"limit":3`,
			`{"success":true,"data":{"web":[{"url":"https://a.com","title":"T","description":"S","markdown":"C"}]}}`}, want, 1},
		{call{"valyu", "POST", "/v1/search", `"max_num_results":3`,
			`{"success":true,"results":[{"title":"T","url":"https://a.com","content":"C","description":"S"}]}`}, want, 1},
		{call{"youcom", "POST", "/v1/search", `"count":3`,
			`{"results":{"web":[{"url":"https://a.com","title":"T","description":"S","contents":{"markdown":"C"}}]}}`}, want, 1},
		{call{"serper", "POST", "/search", `"num":3`,
			`{"organic":[{"title":"T","link":"https://a.com","snippet":"S"}]}`}, ami.Result{Title: "T", URL: "https://a.com", Snippet: "S"}, 1},
		{call{"jina", "GET", "/golang", "/golang",
			`{"code":200,"data":[{"title":"T","url":"https://a.com","description":"S","content":"C"}]}`}, want, 1},
		{call{"spider", "POST", "/search", `"num":3`,
			`{"content":[{"title":"T","description":"S","url":"https://a.com"}]}`}, ami.Result{Title: "T", URL: "https://a.com", Snippet: "S"}, 1},
		{call{"brave", "GET", "/res/v1/web/search", `count=3`,
			`{"web":{"results":[{"title":"T","url":"https://a.com","description":"S"}]}}`}, ami.Result{Title: "T", URL: "https://a.com", Snippet: "S"}, 1},
		{call{"perplexity", "POST", "/search", `"max_results":3`,
			`{"results":[{"title":"T","url":"https://a.com","snippet":"S"}]}`}, ami.Result{Title: "T", URL: "https://a.com", Snippet: "S"}, 1},
		{call{"serpapi", "GET", "/search.json", `api_key=k`,
			`{"search_metadata":{"status":"Success"},"organic_results":[{"title":"T","link":"https://a.com","snippet":"S"},{"link":"b"},{"link":"c"},{"link":"d"}]}`},
			ami.Result{Title: "T", URL: "https://a.com", Snippet: "S"}, 3},
		{call{"searxng", "GET", "/search", `format=json`,
			`{"results":[{"url":"https://a.com","title":"T","content":"S"},{"url":"b"},{"url":"c"},{"url":"d"}]}`},
			ami.Result{Title: "T", URL: "https://a.com", Snippet: "S"}, 3},
		{call{"deepseek", "POST", "/v1/tools/search", `"count":3`,
			`{"results":[{"rerank_score":2.4,"title":"T","url":"https://a.com","snippet":"S","summary":"long","content":"C","authority":3}]}`}, want, 1},
		{call{"brightdata", "POST", "/request", `"zone":"serp","url":"https://www.google.com/search?q=golang`,
			`{"organic":[{"title":"T","link":"https://a.com","description":"S"}]}`}, ami.Result{Title: "T", URL: "https://a.com", Snippet: "S"}, 1},
	}
	if n := implementing[ami.Searcher](); len(cases) != n {
		t.Fatalf("%d search cases for %d searchers", len(cases), n)
	}

	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			s := serve[ami.Searcher](t, tc.call)
			res, err := s.Search(context.Background(), ami.SearchRequest{Query: "golang", Limit: 3})
			if err != nil {
				t.Fatal(err)
			}

			if len(res.Results) != tc.wantN {
				t.Fatalf("got %d results, want %d", len(res.Results), tc.wantN)
			}

			if res.Results[0] != tc.want {
				t.Errorf("got %+v, want %+v", res.Results[0], tc.want)
			}

			if len(res.Raw) == 0 {
				t.Error("Raw is empty")
			}
		})
	}
}

func TestScrape(t *testing.T) {
	full := ami.Page{URL: "https://a.com", Title: "T", Content: "C"}
	noTitle := ami.Page{URL: "https://a.com", Content: "C"}
	cases := []struct {
		call
		want ami.Page
	}{
		{call{"exa", "POST", "/contents", `"urls":["https://a.com"],"text":true`,
			`{"results":[{"title":"T","url":"https://a.com","text":"C"}]}`}, full},
		{call{"tavily", "POST", "/extract", `"urls":["https://a.com"]`,
			`{"results":[{"url":"https://a.com","raw_content":"C"}]}`}, noTitle},
		{call{"parallel", "POST", "/v1/extract", `"advanced_settings":{"full_content":true}`,
			`{"results":[{"url":"https://a.com","title":"T","full_content":"C"}]}`}, full},
		{call{"linkup", "POST", "/v1/fetch", `"url":"https://a.com"`, `{"markdown":"C"}`}, noTitle},
		{call{"olostep", "POST", "/v1/scrapes", `"url_to_scrape":"https://a.com","formats":["markdown"]`,
			`{"result":{"markdown_content":"C","page_metadata":{"title":"T"}}}`}, full},
		{call{"tinyfish", "POST", "/", `"urls":["https://a.com"]`,
			`{"results":[{"url":"https://a.com","title":"T","text":"C"}]}`}, full},
		{call{"browserbase", "POST", "/v1/fetch", `"format":"markdown","allowRedirects":true`,
			`{"statusCode":200,"content":"C"}`}, noTitle},
		{call{"firecrawl", "POST", "/v2/scrape", `"url":"https://a.com"`,
			`{"success":true,"data":{"markdown":"C","metadata":{"title":"T","url":"https://a.com","statusCode":200}}}`}, full},
		{call{"valyu", "POST", "/v1/contents", `"urls":["https://a.com"]`,
			`{"success":true,"results":[{"url":"https://a.com","status":"success","title":"T","content":"C"}]}`}, full},
		{call{"youcom", "POST", "/v1/extract", `"url":"https://a.com"`,
			`{"url":"https://a.com","title":"T","contents":{"full_page":{"markdown":"C"}}}`}, full},
		{call{"serper", "POST", "/", `"includeMarkdown":true`,
			`{"text":"plain","markdown":"C","metadata":{"title":"T"}}`}, full},
		{call{"jina", "POST", "/", `"url":"https://a.com"`,
			`{"code":200,"data":{"title":"T","url":"https://a.com","content":"C"}}`}, full},
		{call{"spider", "POST", "/scrape", `"return_format":"markdown"`,
			`[{"url":"https://a.com","content":"C","status":200,"error":null}]`}, noTitle},
		{call{"cloudflare", "POST", "/client/v4/accounts/acct/browser-rendering/markdown", `"url":"https://a.com"`,
			`{"success":true,"result":"C","meta":{"finalUrl":"https://a.com","status":200,"title":"T"}}`}, full},
		{call{"deepseek", "POST", "/v1/tools/fetch", `"url":"https://a.com"`, `{"title":"T","content":"C"}`}, full},
		{call{"brightdata", "POST", "/request", `"zone":"unlocker","url":"https://a.com","format":"raw","data_format":"markdown"`,
			`C`}, noTitle},
	}
	if n := implementing[ami.Scraper](); len(cases) != n {
		t.Fatalf("%d scrape cases for %d scrapers", len(cases), n)
	}

	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			s := serve[ami.Scraper](t, tc.call)
			page, err := s.Scrape(context.Background(), ami.ScrapeRequest{URL: "https://a.com"})
			if err != nil {
				t.Fatal(err)
			}

			got := *page
			got.Raw = nil
			if got.URL != tc.want.URL || got.Title != tc.want.Title || got.Content != tc.want.Content {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestScrapePerURLFailure(t *testing.T) {
	c := serve[ami.Scraper](t, call{"tavily", "POST", "/extract", "", `{"results":[],"failed_results":[{"url":"https://a.com","error":"blocked"}]}`})
	_, err := c.Scrape(context.Background(), ami.ScrapeRequest{URL: "https://a.com"})
	if err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("err = %v, want per-URL failure", err)
	}
}

func TestRateLimitError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"slow down"}`, http.StatusTooManyRequests)
	}))

	defer srv.Close()
	c := exa.New(ami.Config{APIKey: "k", BaseURL: srv.URL})
	_, err := c.Search(context.Background(), ami.SearchRequest{Query: "x"})
	if !errors.Is(err, ami.ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}

	var apiErr *ami.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 429 || apiErr.Provider != "exa" {
		t.Fatalf("err = %#v, want *APIError 429 from exa", err)
	}
}

func TestWrongOptionsType(t *testing.T) {
	c := exa.New(ami.Config{APIKey: "k", BaseURL: "http://unused"})
	_, err := c.Search(context.Background(), ami.SearchRequest{Query: "x", Options: &tavily.SearchOptions{}})
	if err == nil || !strings.Contains(err.Error(), "tavily.SearchOptions") {
		t.Fatalf("err = %v, want Options type error", err)
	}
}

func TestOptionsAreSent(t *testing.T) {
	c := serve[ami.Searcher](t, call{"exa", "POST", "/search", `"type":"deep","contents":{"text":true}`, `{"results":[]}`})
	_, err := c.Search(context.Background(), ami.SearchRequest{Query: "x", Options: exa.SearchOptions{
		Type: "deep", Contents: &exa.Contents{Text: true},
	}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBrightDataHeaderFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Brd-Error", "reject_block")
		w.Write([]byte("blocked page"))
	}))

	defer srv.Close()
	c := brightdata.New(brightdata.Config{APIKey: "k", UnlockerZone: "z", BaseURL: srv.URL})

	_, err := c.Scrape(context.Background(), ami.ScrapeRequest{URL: "https://a.com"})
	if err == nil || !strings.Contains(err.Error(), "reject_block") {
		t.Fatalf("err = %v, want x-brd-error failure", err)
	}
}

func TestBrightDataWrappedSERP(t *testing.T) {
	c := serve[ami.Searcher](t, call{"brightdata", "POST", "/request", "",
		`{"status_code":200,"body":"{\"organic\":[{\"title\":\"T\",\"link\":\"https://a.com\",\"description\":\"S\"}]}"}`})

	res, err := c.Search(context.Background(), ami.SearchRequest{Query: "x"})
	if err != nil {
		t.Fatal(err)
	}

	if len(res.Results) != 1 || res.Results[0].URL != "https://a.com" {
		t.Fatalf("got %+v, want one result from the wrapped body", res.Results)
	}
}

func TestQueryKeyNotInErrors(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	base := srv.URL
	srv.Close() // force a network error, whose message would normally include the full URL
	c := serpapi.New(ami.Config{APIKey: "secret-key", BaseURL: base})
	_, err := c.Search(context.Background(), ami.SearchRequest{Query: "x"})
	if err == nil || strings.Contains(err.Error(), "secret-key") {
		t.Fatalf("err = %v, want a network error without the API key", err)
	}
}

func TestSearXNGJSONDisabledHint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Forbidden", http.StatusForbidden)
	}))

	defer srv.Close()
	_, err := searxng.New(ami.Config{BaseURL: srv.URL}).Search(context.Background(), ami.SearchRequest{Query: "x"})
	var apiErr *ami.APIError
	if !errors.As(err, &apiErr) || !strings.Contains(err.Error(), "search.formats") {
		t.Fatalf("err = %v, want *APIError with settings.yml hint", err)
	}
}
