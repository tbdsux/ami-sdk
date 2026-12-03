package main

import (
	"strings"
	"testing"
)

func TestPlaygroundCurl(t *testing.T) {
	cases := []struct {
		capability string
		req        apiRequest
		want       string
	}{
		{
			"search",
			apiRequest{Query: `it's "go"`, URL: `it's "go"`, Limit: 3, Provider: "exa"},
			`-d '{"query":"it'\''s \"go\"","limit":3,"provider":"exa"}'`,
		},
		{
			"scrape",
			apiRequest{Query: "https://go.dev", URL: "https://go.dev"},
			`-d '{"url":"https://go.dev"}'`,
		},
	}

	for _, c := range cases {
		got := playgroundCurl("http://localhost:8090", c.capability, c.req)
		if !strings.HasPrefix(got, "curl http://localhost:8090/v1/"+c.capability+" \\\n") {
			t.Errorf("%s: wrong URL line:\n%s", c.capability, got)
		}

		if !strings.HasSuffix(got, c.want) {
			t.Errorf("%s: got\n%s\nwant it to end with\n%s", c.capability, got, c.want)
		}
	}
}
