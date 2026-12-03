package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	ami "github.com/tbdsux/ami-sdk"
)

const testKey = "ami_testkey"

// newTestApp returns an empty PocketBase app with the router's collections and hooks.
func newTestApp(t testing.TB) *tests.TestApp {
	t.Helper()
	app, err := tests.NewTestApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	register(app)

	return app
}

// seed saves providers in priority order, each pointed at a fake server, plus the test API key.
func seed(t testing.TB, app core.App, providers ...[2]string) {
	t.Helper()

	for _, p := range providers {
		col, err := app.FindCollectionByNameOrId("providers")
		if err != nil {
			t.Fatal(err)
		}

		r := core.NewRecord(col)
		r.Set("name", p[0])
		r.Set("enabled", true)
		r.Set("config", conf{"api_key": "k", "base_url": p[1]})

		if err := app.Save(r); err != nil {
			t.Fatal(err)
		}
	}

	col, err := app.FindCollectionByNameOrId("api_keys")
	if err != nil {
		t.Fatal(err)
	}

	k := core.NewRecord(col)
	k.Set("name", "test")
	k.Set("hash", hashKey(testKey))
	k.Set("prefix", testKey[:10])

	if err := app.Save(k); err != nil {
		t.Fatal(err)
	}
}

func TestAPI(t *testing.T) {
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"down"}`, http.StatusInternalServerError)
	}))

	defer down.Close()

	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"organic":[{"title":"Go","link":"https://go.dev","snippet":"The Go language"}]}`)
	}))

	defer up.Close()

	factory := func(t testing.TB) *tests.TestApp {
		app := newTestApp(t)
		seed(t, app, [2]string{"tavily", down.URL}, [2]string{"serper", up.URL})

		return app
	}

	auth := map[string]string{"Authorization": "Bearer " + testKey}
	cases := []tests.ApiScenario{
		{
			Name:            "no key",
			Method:          http.MethodPost,
			URL:             "/v1/search",
			Body:            strings.NewReader(`{"query":"go"}`),
			ExpectedStatus:  http.StatusUnauthorized,
			ExpectedContent: []string{`"error":"missing API key`},
		},
		{
			Name:            "wrong key",
			Method:          http.MethodPost,
			URL:             "/v1/search",
			Body:            strings.NewReader(`{"query":"go"}`),
			Headers:         map[string]string{"Authorization": "Bearer ami_nope"},
			ExpectedStatus:  http.StatusUnauthorized,
			ExpectedContent: []string{`"error":"invalid API key"`},
		},
		{
			Name:            "bearer scheme in any case",
			Method:          http.MethodPost,
			URL:             "/v1/search",
			Body:            strings.NewReader(`{"query":"go"}`),
			Headers:         map[string]string{"Authorization": "bEARER  " + testKey},
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"provider":"serper"`},
		},
		{
			Name:            "missing query",
			Method:          http.MethodPost,
			URL:             "/v1/search",
			Body:            strings.NewReader(`{}`),
			Headers:         auth,
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`"error":"query is required"`},
		},
		{
			Name:           "falls back past a failing provider",
			Method:         http.MethodPost,
			URL:            "/v1/search",
			Body:           strings.NewReader(`{"query":"go"}`),
			Headers:        auth,
			ExpectedStatus: http.StatusOK,
			ExpectedContent: []string{
				`"provider":"serper"`,
				`"attempts":[{"provider":"tavily"`,
				`"results":[{"title":"Go","url":"https://go.dev","snippet":"The Go language"}]`,
			},
			NotExpectedContent: []string{`"raw"`, `"pending"`},
			AfterTestFunc:      expectFailovers(1),
		},
		{
			Name:            "pinned provider gets no fallback",
			Method:          http.MethodPost,
			URL:             "/v1/search",
			Body:            strings.NewReader(`{"query":"go","provider":"tavily"}`),
			Headers:         auth,
			ExpectedStatus:  http.StatusBadGateway,
			ExpectedContent: []string{`"error":"all 1 providers failed`},
			AfterTestFunc:   expectFailovers(0),
		},
		{
			Name:            "pinned provider that can't stream",
			Method:          http.MethodPost,
			URL:             "/v1/answer",
			Body:            strings.NewReader(`{"query":"go","stream":true,"provider":"tavily"}`),
			Headers:         auth,
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`"error":"provider \"tavily\" isn't enabled for answer or can't stream it"`},
			AfterTestFunc:   expectLogs(0),
		},
		{
			Name:            "provider without the capability",
			Method:          http.MethodPost,
			URL:             "/v1/research",
			Body:            strings.NewReader(`{"query":"go","provider":"serper"}`),
			Headers:         auth,
			ExpectedStatus:  http.StatusBadRequest,
			ExpectedContent: []string{`"error":"provider \"serper\" isn't enabled for research"`},
		},
		{
			Name:               "stream that fails before any text gets a JSON error",
			Method:             http.MethodPost,
			URL:                "/v1/research",
			Body:               strings.NewReader(`{"query":"go","stream":true}`),
			Headers:            auth,
			ExpectedStatus:     http.StatusBadGateway,
			ExpectedContent:    []string{`"attempts":[{"provider":"tavily"`},
			NotExpectedContent: []string{`event: done`},
		},
		{
			Name:            "routing order",
			Method:          http.MethodGet,
			URL:             "/v1/providers",
			Headers:         auth,
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"search":["tavily","serper"]`, `"research":["tavily"]`},
		},
		{
			Name:            "dashboard refuses a cross-site post",
			Method:          http.MethodPost,
			URL:             "/login",
			Headers:         map[string]string{"Sec-Fetch-Site": "cross-site"},
			ExpectedStatus:  http.StatusForbidden,
			ExpectedContent: []string{"Cross-origin request refused"},
		},
		{
			Name:            "API takes a cross-site call",
			Method:          http.MethodPost,
			URL:             "/v1/search",
			Body:            strings.NewReader(`{"query":"go"}`),
			Headers:         map[string]string{"Authorization": "Bearer " + testKey, "Sec-Fetch-Site": "cross-site"},
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`"provider":"serper"`},
		},
		{
			Name:           "dashboard sends a fresh install to setup",
			Method:         http.MethodGet,
			URL:            "/providers",
			ExpectedStatus: http.StatusSeeOther,
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				if loc := res.Header.Get("Location"); loc != "/setup" {
					t.Errorf("Location = %q, want /setup", loc)
				}
			},
		},
	}

	for _, s := range cases {
		s.TestAppFactory = factory
		s.Test(t)
	}
}

// expectLogs checks how many requests the router logged.
func expectLogs(n int) func(t testing.TB, app *tests.TestApp, res *http.Response) {
	return func(t testing.TB, app *tests.TestApp, res *http.Response) {
		got, err := app.CountRecords("requests")
		if err != nil || got != int64(n) {
			t.Errorf("logged %d requests (err %v), want %d", got, err, n)
		}
	}
}

// expectFailovers checks the failovers of the one request the router logged.
func expectFailovers(n int) func(t testing.TB, app *tests.TestApp, res *http.Response) {
	return func(t testing.TB, app *tests.TestApp, res *http.Response) {
		recs, err := app.FindAllRecords("requests")
		if err != nil || len(recs) != 1 || recs[0].GetInt("failovers") != n {
			t.Errorf("logged %d requests (err %v), want 1 with %d failovers", len(recs), err, n)
		}
	}
}

func TestEmptyStream(t *testing.T) {
	done := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))

	defer done.Close()

	s := tests.ApiScenario{
		Name:            "a stream with no text still ends with a done event",
		Method:          http.MethodPost,
		URL:             "/v1/answer",
		Body:            strings.NewReader(`{"query":"go","stream":true}`),
		Headers:         map[string]string{"Authorization": "Bearer " + testKey},
		ExpectedStatus:  http.StatusOK,
		ExpectedContent: []string{"event: done\ndata: {\"provider\":\"exa\"}"},
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			app := newTestApp(t)
			seed(t, app, [2]string{"exa", done.URL})

			return app
		},
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
				t.Errorf("Content-Type = %q, want text/event-stream", ct)
			}
		},
	}

	s.Test(t)
}

func TestLogRequest(t *testing.T) {
	boom := errors.New("boom")
	hungUp := fmt.Errorf("exa: %w", context.Canceled)
	pending := &ami.PendingError{Provider: "a", ID: "job1", Err: context.DeadlineExceeded}
	cases := []struct {
		name      string
		err       error
		ok        bool
		status    int
		failovers int
	}{
		{"served after one failover", nil, true, http.StatusOK, 1},
		{"failed with fallback off", boom, false, http.StatusBadGateway, 0},
		{"job still pending", pending, true, http.StatusAccepted, 0},
		{"client hung up", hungUp, false, statusClientClosed, 0},
	}

	app := newTestApp(t)
	defer app.Cleanup()

	failed := []attempt{{Provider: "a", Error: "boom"}}
	for _, c := range cases {
		logRequest(app, apiCall{capability: "search", key: c.name}, "a", statusFor(c.err), 0, failed, c.err)

		r, err := app.FindFirstRecordByData("requests", "key", c.name)
		if err != nil {
			t.Fatal(err)
		}

		if r.GetBool("ok") != c.ok || r.GetInt("status") != c.status || r.GetInt("failovers") != c.failovers {
			t.Errorf("%s: ok %v, status %d, failovers %d; want %v, %d, %d", c.name,
				r.GetBool("ok"), r.GetInt("status"), r.GetInt("failovers"), c.ok, c.status, c.failovers)
		}
	}
}

func TestOverviewSkipsHangUps(t *testing.T) {
	headers := map[string]string{}
	s := tests.ApiScenario{
		Name:            "a client hanging up doesn't count against the provider",
		Method:          http.MethodGet,
		URL:             "/",
		Headers:         headers,
		BeforeTestFunc:  signIn("admin@example.com", headers),
		ExpectedStatus:  http.StatusOK,
		ExpectedContent: []string{"100%</span>"},
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			app := usersApp(t)
			for _, err := range []error{nil, context.Canceled} {
				logRequest(app, apiCall{capability: "search"}, "exa", statusFor(err), time.Millisecond, nil, err)
			}

			return app
		},
	}

	s.Test(t)
}

func TestSetup(t *testing.T) {
	app := newTestApp(t)
	defer app.Cleanup()

	col, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatal(err)
	}

	installer := core.NewRecord(col)
	installer.SetEmail(core.DefaultInstallerEmail)
	installer.SetRandomPassword()

	if err := app.Save(installer); err != nil {
		t.Fatal(err)
	}

	token, err := installer.NewStaticAuthToken(time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	if !needsSetup(app) || installerToken(app, "nope") || !installerToken(app, token) {
		t.Fatal("before setup: want setup needed and only the installer token accepted")
	}

	s := settings{Fallback: false, Timeout: 5, LongTimeout: 50, RetentionDays: 7}
	if _, err := createAdmin(app, "admin@example.com", "a-long-password", "My Router", s); err != nil {
		t.Fatal(err)
	}

	got, _ := loadSettings(app)

	if needsSetup(app) || installerToken(app, token) {
		t.Error("after setup: want setup done and the installer token rejected")
	}

	if got != s || app.Settings().Meta.AppName != "My Router" {
		t.Errorf("after setup: settings %+v, app name %q", got, app.Settings().Meta.AppName)
	}
}

func TestSetupIsAllOrNothing(t *testing.T) {
	app := newTestApp(t)
	defer app.Cleanup()

	// PocketBase refuses an app name over 255 characters, after the admin would be saved.
	_, err := createAdmin(app, "admin@example.com", "a-long-password", strings.Repeat("x", 300), defaultSettings)
	if err == nil || !needsSetup(app) {
		t.Errorf("err %v, setup still needed %v; want an error and setup still open", err, needsSetup(app))
	}
}

func TestLoadSettingsKeepsTimeoutsPositive(t *testing.T) {
	app := newTestApp(t)
	defer app.Cleanup()

	if err := saveSettings(app, settings{Timeout: 0, LongTimeout: -1}); err != nil {
		t.Fatal(err)
	}

	got, _ := loadSettings(app)
	if got.Timeout != defaultSettings.Timeout || got.LongTimeout != defaultSettings.LongTimeout {
		t.Errorf("timeouts %d and %d, want the defaults", got.Timeout, got.LongTimeout)
	}
}

func TestProviderFormKeepsInput(t *testing.T) {
	runAs(t, []asCase{
		{"member@example.com", tests.ApiScenario{
			Name:            "a missing field keeps what was typed in the others",
			Method:          http.MethodPost,
			URL:             "/providers/cloudflare",
			Body:            strings.NewReader("account_id=acct-123&enabled=on"),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{"Missing: API token", `value="acct-123"`},
			AfterTestFunc:   expectCount("providers", 0),
		}},
	})
}

func TestRemoveOptionalSecret(t *testing.T) {
	cases := []tests.ApiScenario{
		{
			Name:            "a saved optional secret can be removed",
			Method:          http.MethodGet,
			URL:             "/providers",
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`name="remove_api_key"`, "Remove the saved value"},
		},
		{
			Name:               "ticking remove deletes it",
			Method:             http.MethodPost,
			URL:                "/providers/jina",
			Body:               strings.NewReader("api_key=&remove_api_key=on&enabled=on"),
			ExpectedStatus:     http.StatusOK,
			ExpectedContent:    []string{"Saved"},
			NotExpectedContent: []string{`name="remove_api_key"`},
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				if c := providerConf(findProvider(app, "jina")); c["api_key"] != "" {
					t.Errorf("api_key = %q, want it removed", c["api_key"])
				}
			},
		},
	}

	for _, s := range cases {
		s.Headers = map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
		s.BeforeTestFunc = signIn("member@example.com", s.Headers)
		// Jina's API key is optional, since it can scrape without one.
		s.TestAppFactory = func(t testing.TB) *tests.TestApp {
			app := usersApp(t)
			seed(t, app, [2]string{"jina", ""})

			return app
		}

		s.Test(t)
	}
}

func TestPlaygroundKeyName(t *testing.T) {
	runAs(t, []asCase{
		{"member@example.com", tests.ApiScenario{
			Name:            "no API key can take the name the log gives playground runs",
			Method:          http.MethodPost,
			URL:             "/keys",
			Body:            strings.NewReader("name=+PlayGround+"),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{"is reserved for playground runs"},
			AfterTestFunc:   expectCount("api_keys", 0),
		}},
	})
}

func TestCSP(t *testing.T) {
	cases := []struct {
		url, auth, content, want string
	}{
		{"/setup", "", "Set up your router", dashboardCSP},
		{"/v1/providers", "Bearer " + testKey, `"search":`, ""},
	}

	for _, c := range cases {
		s := tests.ApiScenario{
			Name:            "Content-Security-Policy on " + c.url,
			Method:          http.MethodGet,
			URL:             c.url,
			Headers:         map[string]string{"Authorization": c.auth},
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{c.content},
			TestAppFactory: func(t testing.TB) *tests.TestApp {
				app := newTestApp(t)
				seed(t, app)

				return app
			},
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				if got := res.Header.Get("Content-Security-Policy"); got != c.want {
					t.Errorf("Content-Security-Policy = %q, want %q", got, c.want)
				}
			},
		}

		s.Test(t)
	}
}
