package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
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
			AfterTestFunc:      expectLogs(1),
		},
		{
			Name:            "pinned provider gets no fallback",
			Method:          http.MethodPost,
			URL:             "/v1/search",
			Body:            strings.NewReader(`{"query":"go","provider":"tavily"}`),
			Headers:         auth,
			ExpectedStatus:  http.StatusBadGateway,
			ExpectedContent: []string{`"error":"all 1 providers failed`},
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
