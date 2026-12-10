package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/tests"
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

func TestPlaygroundProviders(t *testing.T) {
	cases := []struct {
		name          string
		seed          [][2]string
		want, notWant []string
	}{
		{
			// Bright Data serves search and scrape only once their zones are set.
			name: "lists only providers that can take a run, with the endpoints they serve",
			seed: [][2]string{{"exa", ""}, {"tavily", ""}, {"brightdata", ""}},
			want: []string{`data-value="exa" data-serves="search scrape answer research"`},
			notWant: []string{
				`data-value="tavily"`,
				`data-value="serper"`,
				`data-value="brightdata"`,
				"No provider is set up yet",
			},
		},
		{
			name:    "says to add a provider when none is set up",
			want:    []string{"No provider is set up yet", `<button class="btn" disabled>`},
			notWant: []string{`data-value="exa"`},
		},
	}

	for _, c := range cases {
		s := tests.ApiScenario{
			Name:               c.name,
			Method:             http.MethodGet,
			URL:                "/playground",
			Headers:            map[string]string{},
			ExpectedStatus:     http.StatusOK,
			ExpectedContent:    c.want,
			NotExpectedContent: c.notWant,
		}

		s.BeforeTestFunc = signIn("member@example.com", s.Headers)
		s.TestAppFactory = func(t testing.TB) *tests.TestApp {
			app := usersApp(t)
			seed(t, app, c.seed...)
			disable(t, app, "tavily")

			return app
		}

		s.Test(t)
	}
}

// disable turns off a seeded provider, if there is one.
func disable(t testing.TB, app *tests.TestApp, name string) {
	t.Helper()

	rec := findProvider(app, name)
	if rec == nil {
		return
	}

	rec.Set("enabled", false)

	if err := app.Save(rec); err != nil {
		t.Fatal(err)
	}
}

func TestProviderSwitch(t *testing.T) {
	cases := []struct {
		name   string
		seeded bool
		body   string
		want   bool
	}{
		// The switch is locked until then, so the browser sends no "enabled".
		{"saving keys the first time turns the provider on", false, "api_key=k", true},
		{"a set-up provider can be turned off", true, "api_key=", false},
		{"and on again", true, "api_key=&enabled=on", true},
	}

	for _, c := range cases {
		s := tests.ApiScenario{
			Name:            c.name,
			Method:          http.MethodPost,
			URL:             "/providers/exa",
			Body:            strings.NewReader(c.body),
			Headers:         map[string]string{"Content-Type": "application/x-www-form-urlencoded"},
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{"Saved"},
		}

		s.BeforeTestFunc = signIn("member@example.com", s.Headers)
		s.TestAppFactory = func(t testing.TB) *tests.TestApp {
			app := usersApp(t)
			if c.seeded {
				seed(t, app, [2]string{"exa", ""})
			}

			return app
		}

		s.AfterTestFunc = func(t testing.TB, app *tests.TestApp, res *http.Response) {
			if got := findProvider(app, "exa").GetBool("enabled"); got != c.want {
				t.Errorf("enabled = %v, want %v", got, c.want)
			}
		}

		s.Test(t)
	}
}

func TestProviderEnabledSwitch(t *testing.T) {
	cases := []struct {
		name    string
		seeded  bool
		body    string
		status  int
		content string
		want    bool
	}{
		{"flipping the switch off saves it", true, "", http.StatusOK, ">Off<", false},
		{"flipping it on saves it", true, "enabled=on", http.StatusOK, ">Active<", true},
		{"a provider not set up can't be switched", false, "enabled=on", http.StatusBadRequest, "keys first", false},
	}

	for _, c := range cases {
		s := tests.ApiScenario{
			Name:            c.name,
			Method:          http.MethodPost,
			URL:             "/providers/exa/enabled",
			Body:            strings.NewReader(c.body),
			Headers:         map[string]string{"Content-Type": "application/x-www-form-urlencoded"},
			ExpectedStatus:  c.status,
			ExpectedContent: []string{c.content},
			// Only the badge comes back, so the card's fields keep what was typed.
			NotExpectedContent: []string{"<form", "<details"},
		}

		s.BeforeTestFunc = signIn("member@example.com", s.Headers)
		s.TestAppFactory = func(t testing.TB) *tests.TestApp {
			app := usersApp(t)
			if c.seeded {
				seed(t, app, [2]string{"exa", ""})
			}

			return app
		}

		s.AfterTestFunc = func(t testing.TB, app *tests.TestApp, res *http.Response) {
			rec := findProvider(app, "exa")
			if got := rec != nil && rec.GetBool("enabled"); got != c.want {
				t.Errorf("enabled = %v, want %v", got, c.want)
			}
		}

		s.Test(t)
	}
}
