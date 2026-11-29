package ami_test

import (
	"context"
	"errors"
	"testing"
	"time"

	ami "github.com/tbdsux/ami-sdk"
)

func TestCrawl(t *testing.T) {
	fastPoll(t)
	cases := []struct {
		name, wantCreate string
		routes           routes
		wantID           string
		want             ami.Page // the first page; every case returns two good pages
	}{
		{"firecrawl", `"url":"https://a.com","limit":50`, routes{
			"POST /v2/crawl": {`{"success":true,"id":"c1"}`},
			"GET /v2/crawl/c1": {
				`{"status":"scraping"}`,
				`{"status":"completed"}`,
				`{"status":"completed","next":"https://api.firecrawl.dev/v2/crawl/c1?skip=2","data":[` +
					`{"markdown":"C","metadata":{"title":"T","url":"https://a.com","statusCode":200}},` +
					`{"markdown":"gone","metadata":{"url":"https://a.com/404","statusCode":404}}]}`,
				`{"status":"completed","data":[{"markdown":"D","metadata":{"title":"U","url":"https://a.com/b","statusCode":200}}]}`,
			},
		}, "c1", ami.Page{URL: "https://a.com", Title: "T", Content: "C"}},
		{"tavily", `"url":"https://a.com","limit":50`, routes{
			"POST /crawl": {`{"base_url":"a.com","results":[{"url":"https://a.com","raw_content":"C"},{"url":"https://a.com/b","raw_content":"D"}]}`},
		}, "", ami.Page{URL: "https://a.com", Content: "C"}},
		{"spider", `"limit":50,"return_format":"markdown"`, routes{
			"POST /crawl": {`[{"url":"https://a.com","content":"C","status":200,"error":null},` +
				`{"url":"https://a.com/x","content":"","status":404,"error":"not found"},` +
				`{"url":"https://a.com/b","content":"D","status":200,"error":null}]`},
		}, "", ami.Page{URL: "https://a.com", Content: "C"}},
		{"olostep", `"start_url":"https://a.com","max_pages":50`, routes{
			"POST /v1/crawls":         {`{"id":"c1","status":"in_progress"}`},
			"GET /v1/crawls/c1":       {`{"status":"in_progress"}`, `{"status":"completed","pages_count":2}`},
			"GET /v1/crawls/c1/pages": {`{"pages":[{"url":"https://a.com","retrieve_id":"r1"}],"cursor":1}`, `{"pages":[{"url":"https://a.com/b","retrieve_id":"r2"}]}`},
			"GET /v1/retrieve":        {`{"markdown_content":"C"}`, `{"markdown_content":"D"}`},
		}, "c1", ami.Page{URL: "https://a.com", Content: "C"}},
		{"cloudflare", `"limit":50,"formats":["markdown"]`, routes{
			"POST /client/v4/accounts/acct/browser-run/crawl": {`{"success":true,"result":"c1"}`},
			"GET /client/v4/accounts/acct/browser-run/crawl/c1": {
				`{"success":true,"result":{"status":"running"}}`,
				`{"success":true,"result":{"status":"completed"}}`,
				`{"success":true,"result":{"status":"completed","cursor":"p2","records":[{"url":"https://a.com","status":"completed","markdown":"C","metadata":{"title":"T","url":"https://a.com"}}]}}`,
				`{"success":true,"result":{"status":"completed","records":[{"url":"https://a.com/b","status":"completed","markdown":"D","metadata":{"url":"https://a.com/b"}}]}}`,
			},
		}, "c1", ami.Page{URL: "https://a.com", Title: "T", Content: "C"}},
	}
	if n := implementing[ami.Crawler](); len(cases) != n {
		t.Fatalf("%d crawl cases for %d crawlers", len(cases), n)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := serveRoutes[ami.Crawler](t, tc.name, tc.wantCreate, tc.routes)
			res, err := c.Crawl(context.Background(), ami.CrawlRequest{URL: "https://a.com"})
			if err != nil {
				t.Fatal(err)
			}

			if res.ID != tc.wantID || len(res.Pages) != 2 || len(res.Raw) == 0 {
				t.Fatalf("ID=%q pages=%+v Raw=%d bytes, want %q, 2 pages, non-empty Raw",
					res.ID, res.Pages, len(res.Raw), tc.wantID)
			}

			if p := res.Pages[0]; p.URL != tc.want.URL || p.Title != tc.want.Title || p.Content != tc.want.Content {
				t.Errorf("first page = %+v, want %+v", p, tc.want)
			}

			if res.Pages[1].Content != "D" {
				t.Errorf("second page = %+v, want Content D", res.Pages[1])
			}
		})
	}
}

func TestCrawlPendingThenResume(t *testing.T) {
	fastPoll(t)
	c := serveRoutes[ami.Crawler](t, "firecrawl", "", routes{
		"POST /v2/crawl":   {`{"success":true,"id":"c1"}`},
		"GET /v2/crawl/c1": {`{"status":"scraping"}`},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := c.Crawl(ctx, ami.CrawlRequest{URL: "https://a.com"})
	var pending *ami.PendingError
	if !errors.As(err, &pending) || pending.ID != "c1" {
		t.Fatalf("err = %v, want *PendingError for c1", err)
	}

	c = serveRoutes[ami.Crawler](t, "firecrawl", "", routes{ // no POST route: resuming must not start a new crawl
		"GET /v2/crawl/c1": {`{"status":"completed","data":[{"markdown":"C","metadata":{"url":"https://a.com","statusCode":200}}]}`},
	})

	res, err := c.Crawl(context.Background(), ami.CrawlRequest{ResumeID: pending.ID})
	if err != nil || len(res.Pages) != 1 {
		t.Fatalf("resume: res=%+v err=%v, want one page", res, err)
	}
}
