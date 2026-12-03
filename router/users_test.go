package main

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
)

// usersApp returns a test app with an admin, a member with an unused setup
// link, and an account in PocketBase's public "users" collection.
func usersApp(t testing.TB) *tests.TestApp {
	t.Helper()
	app := newTestApp(t)

	for _, u := range [][3]string{
		{core.CollectionNameSuperusers, "admin@example.com", "testadmin000001"},
		{"members", "member@example.com", "testmember00001"},
		{"users", "outsider@example.com", "testoutsider001"},
	} {
		col, err := app.FindCollectionByNameOrId(u[0])
		if err != nil {
			t.Fatal(err)
		}

		rec := core.NewRecord(col)
		rec.Id = u[2]
		rec.SetEmail(u[1])
		rec.SetPassword("a-long-password")

		if err := app.Save(rec); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := newInvite(app, "member@example.com", "member"); err != nil {
		t.Fatal(err)
	}

	return app
}

// signIn returns a BeforeTestFunc that puts the session cookie for email's
// account in headers.
func signIn(email string, headers map[string]string) func(testing.TB, *tests.TestApp, *core.ServeEvent) {
	return func(t testing.TB, app *tests.TestApp, _ *core.ServeEvent) {
		for _, col := range []string{core.CollectionNameSuperusers, "members", "users"} {
			rec, err := app.FindAuthRecordByEmail(col, email)
			if err != nil {
				continue
			}

			token, err := rec.NewAuthToken()
			if err != nil {
				t.Fatal(err)
			}

			headers["Cookie"] = sessionCookie + "=" + token

			return
		}

		t.Fatalf("no account for %s", email)
	}
}

func TestUserRoles(t *testing.T) {
	const admin, member = "admin@example.com", "member@example.com"
	forbidden := []string{`"status":403`}
	cases := []asCase{
		{member, tests.ApiScenario{
			Name:               "member uses the dashboard without admin links",
			Method:             http.MethodGet,
			URL:                "/providers",
			ExpectedStatus:     http.StatusOK,
			ExpectedContent:    []string{`href="/routing"`},
			NotExpectedContent: []string{`href="/users"`, `href="/settings"`, `href="/_/"`},
		}},
		{member, tests.ApiScenario{
			Name:            "member can't open users",
			Method:          http.MethodGet,
			URL:             "/users",
			ExpectedStatus:  http.StatusForbidden,
			ExpectedContent: forbidden,
		}},
		{member, tests.ApiScenario{
			Name:            "member can't change settings",
			Method:          http.MethodPost,
			URL:             "/settings",
			ExpectedStatus:  http.StatusForbidden,
			ExpectedContent: forbidden,
		}},
		{member, tests.ApiScenario{
			Name:            "member can't make setup links",
			Method:          http.MethodPost,
			URL:             "/users",
			Body:            strings.NewReader("email=x%40example.com&role=admin"),
			ExpectedStatus:  http.StatusForbidden,
			ExpectedContent: forbidden,
			AfterTestFunc:   expectCount("invites", 1),
		}},
		{"outsider@example.com", tests.ApiScenario{
			Name:           "account from PocketBase's public users collection is sent to sign in",
			Method:         http.MethodGet,
			URL:            "/providers",
			ExpectedStatus: http.StatusSeeOther,
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				if loc := res.Header.Get("Location"); loc != "/login" {
					t.Errorf("Location = %q, want /login", loc)
				}
			},
		}},
		{admin, tests.ApiScenario{
			Name:               "admin sees admins, members and unused links",
			Method:             http.MethodGet,
			URL:                "/users",
			ExpectedStatus:     http.StatusOK,
			ExpectedContent:    []string{admin + ` <span`, member, "Unused setup links", `href="/users"`},
			NotExpectedContent: []string{"outsider@example.com", "/users/admin/testadmin000001"},
		}},
		{admin, tests.ApiScenario{
			Name:            "admin can't remove themself",
			Method:          http.MethodDelete,
			URL:             "/users/admin/testadmin000001",
			ExpectedStatus:  http.StatusForbidden,
			ExpectedContent: forbidden,
		}},
		{admin, tests.ApiScenario{
			Name:            "removing a member revokes their setup link",
			Method:          http.MethodDelete,
			URL:             "/users/member/testmember00001",
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{admin},
			AfterTestFunc:   expectCount("invites", 0),
		}},
		{admin, tests.ApiScenario{
			Name:            "a link can't change an account's role",
			Method:          http.MethodPost,
			URL:             "/users",
			Body:            strings.NewReader("email=member%40example.com&role=admin"),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{"already has an account with the member role"},
		}},
		{admin, tests.ApiScenario{
			Name:            "admin makes a setup link",
			Method:          http.MethodPost,
			URL:             "/users",
			Body:            strings.NewReader("email=New%40Example.com&role=admin"),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{"/invite/", "Send this link to new@example.com so they can set up their account"},
			AfterTestFunc:   expectCount("invites", 2),
		}},
		{admin, tests.ApiScenario{
			Name:            "no setup link for PocketBase's installer email",
			Method:          http.MethodPost,
			URL:             "/users",
			Body:            strings.NewReader("email=__PBInstaller%40example.com&role=admin"),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{"__pbinstaller@example.com is reserved by PocketBase"},
			AfterTestFunc:   expectCount("invites", 1),
		}},
		{"", tests.ApiScenario{
			Name:           "sign-in ignores the email's case",
			Method:         http.MethodPost,
			URL:            "/login",
			Body:           strings.NewReader("email=Member%40Example.com&password=a-long-password"),
			ExpectedStatus: http.StatusSeeOther,
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				if loc := res.Header.Get("Location"); loc != "/" {
					t.Errorf("Location = %q, want /", loc)
				}
			},
		}},
		{"", tests.ApiScenario{
			Name:            "unknown setup link",
			Method:          http.MethodGet,
			URL:             "/invite/nope",
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{"This link doesn't work"},
		}},
	}

	runAs(t, cases)
}

func TestAccount(t *testing.T) {
	const member = "member@example.com"
	cases := []asCase{
		{member, tests.ApiScenario{
			Name:            "member opens their account",
			Method:          http.MethodGet,
			URL:             "/account",
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{`value="member@example.com"`, "Account: </span>member@example.com"},
		}},
		{member, tests.ApiScenario{
			Name:            "wrong current password changes nothing",
			Method:          http.MethodPost,
			URL:             "/account",
			Body:            strings.NewReader("email=x%40example.com&current=wrong"),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{"Your current password is wrong"},
			AfterTestFunc:   expectSignIn(member, "a-long-password"),
		}},
		{member, tests.ApiScenario{
			Name:            "email another account uses",
			Method:          http.MethodPost,
			URL:             "/account",
			Body:            strings.NewReader("email=admin%40example.com&current=a-long-password"),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{"Another account already uses admin@example.com"},
		}},
		{member, tests.ApiScenario{
			Name:            "PocketBase's installer email",
			Method:          http.MethodPost,
			URL:             "/account",
			Body:            strings.NewReader("email=__pbinstaller%40example.com&current=a-long-password"),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{"__pbinstaller@example.com is reserved by PocketBase"},
			AfterTestFunc:   expectSignIn(member, "a-long-password"),
		}},
		{member, tests.ApiScenario{
			Name:   "new email and password keep this browser signed in",
			Method: http.MethodPost,
			URL:    "/account",
			Body: strings.NewReader(
				"email=Renamed%40example.com&password=new-password&confirm=new-password&current=a-long-password",
			),
			ExpectedStatus:  http.StatusOK,
			ExpectedContent: []string{"Saved", "Account: </span>renamed@example.com"},
			AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
				expectSignIn("renamed@example.com", "new-password")(t, app, res)
				expectCount("invites", 0)(t, app, res)

				if !strings.Contains(res.Header.Get("Set-Cookie"), sessionCookie+"=") {
					t.Error("no fresh session cookie")
				}
			},
		}},
	}

	runAs(t, cases)
}

func TestRenameRevokesInvite(t *testing.T) {
	headers := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	s := tests.ApiScenario{
		Name:            "taking an invited email revokes its setup link",
		Method:          http.MethodPost,
		URL:             "/account",
		Body:            strings.NewReader("email=bob%40example.com&current=a-long-password"),
		Headers:         headers,
		BeforeTestFunc:  signIn("member@example.com", headers),
		ExpectedStatus:  http.StatusOK,
		ExpectedContent: []string{"Saved"},
		// Otherwise Bob's link would reset this account's password.
		AfterTestFunc: expectCount("invites", 0),
		TestAppFactory: func(t testing.TB) *tests.TestApp {
			app := usersApp(t)
			if _, err := newInvite(app, "bob@example.com", "member"); err != nil {
				t.Fatal(err)
			}

			return app
		},
	}

	s.Test(t)
}

func TestFindUserIgnoresCase(t *testing.T) {
	app := usersApp(t)
	defer app.Cleanup()

	// Made in the PocketBase admin, so not lowercased like the dashboard's own accounts.
	col, err := app.FindCollectionByNameOrId("members")
	if err != nil {
		t.Fatal(err)
	}

	rec := core.NewRecord(col)
	rec.SetEmail("Mixed@Example.com")
	rec.SetPassword("a-long-password")

	if err := app.Save(rec); err != nil {
		t.Fatal(err)
	}

	for _, email := range []string{"mixed@example.com", "MIXED@EXAMPLE.COM", "ADMIN@example.com"} {
		if findUser(app, email) == nil {
			t.Errorf("findUser(%q) = nil", email)
		}
	}

	if findUser(app, "__PBInstaller@example.com") != nil {
		t.Error("findUser found PocketBase's installer email")
	}
}

// asCase is an API scenario sent with the session cookie of the account with
// email as, when as is set.
type asCase struct {
	as string
	tests.ApiScenario
}

// runAs runs each case against a fresh usersApp.
func runAs(t *testing.T, cases []asCase) {
	for _, c := range cases {
		s := c.ApiScenario
		s.TestAppFactory = usersApp
		s.Headers = map[string]string{"Content-Type": "application/x-www-form-urlencoded"}

		if c.as != "" {
			s.BeforeTestFunc = signIn(c.as, s.Headers)
		}

		s.Test(t)
	}
}

// expectSignIn checks that email's account takes password.
func expectSignIn(email, password string) func(t testing.TB, app *tests.TestApp, res *http.Response) {
	return func(t testing.TB, app *tests.TestApp, res *http.Response) {
		if user := findUser(app, email); user == nil || !user.ValidatePassword(password) {
			t.Errorf("%s can't sign in with %q", email, password)
		}
	}
}

// expectCount checks how many records a collection holds after the request.
func expectCount(collection string, n int) func(t testing.TB, app *tests.TestApp, res *http.Response) {
	return func(t testing.TB, app *tests.TestApp, res *http.Response) {
		got, err := app.CountRecords(collection)
		if err != nil || got != int64(n) {
			t.Errorf("%s holds %d records (err %v), want %d", collection, got, err, n)
		}
	}
}

func TestSetupLinks(t *testing.T) {
	app := usersApp(t)
	defer app.Cleanup()

	stale, err := newInvite(app, "new@example.com", "member")
	if err != nil {
		t.Fatal(err)
	}

	token, err := newInvite(app, "new@example.com", "member")
	if err != nil {
		t.Fatal(err)
	}

	if findInvite(app, stale) != nil {
		t.Error("a replaced link still works")
	}

	user, err := acceptInvite(app, token, "first-password")
	if err != nil {
		t.Fatal(err)
	}

	set, reusable := user.ValidatePassword("first-password"), findInvite(app, token) != nil
	if user.Collection().Name != "members" || !set || reusable {
		t.Errorf("invite: account in %q, password set %v, link reusable %v", user.Collection().Name, set, reusable)
	}

	if _, err := acceptInvite(app, token, "used-again"); !errors.Is(err, errNoInvite) {
		t.Errorf("used link: err %v, want errNoInvite", err)
	}

	token, _ = newInvite(app, "new@example.com", "member")
	again, err := acceptInvite(app, token, "second-password")
	if err != nil || again.Id != user.Id || !again.ValidatePassword("second-password") {
		t.Errorf("reset: err %v, same account %v", err, again != nil && again.Id == user.Id)
	}

	// The admin account appeared after a member link was made for its email.
	token, _ = newInvite(app, "admin@example.com", "member")
	if _, err := acceptInvite(app, token, "taken-over"); !errors.Is(err, errRoleChanged) {
		t.Errorf("member link for an admin: err %v, want errRoleChanged", err)
	}

	inv := findInvite(app, token)
	inv.Set("expires", time.Now().Add(-time.Minute))

	if err := app.Save(inv); err != nil || findInvite(app, token) != nil {
		t.Errorf("expired link still works (save err %v)", err)
	}
}

func TestLogoutEndsEverySession(t *testing.T) {
	headers := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	s := tests.ApiScenario{
		Name:           "signing out voids the session token, not just this browser's cookie",
		Method:         http.MethodPost,
		URL:            "/logout",
		Headers:        headers,
		BeforeTestFunc: signIn("member@example.com", headers),
		ExpectedStatus: http.StatusSeeOther,
		TestAppFactory: usersApp,
		AfterTestFunc: func(t testing.TB, app *tests.TestApp, res *http.Response) {
			// A copy of the cookie, say on another device, would send this same token.
			token := strings.TrimPrefix(headers["Cookie"], sessionCookie+"=")
			if _, err := app.FindAuthRecordByToken(token, core.TokenTypeAuth); err == nil {
				t.Error("the old session token still works")
			}

			c := res.Header.Get("Set-Cookie")
			if !strings.Contains(c, "Max-Age=0") || !strings.Contains(c, "SameSite=Lax") {
				t.Errorf("Set-Cookie = %q, want the cookie cleared with SameSite=Lax", c)
			}
		},
	}

	s.Test(t)
}

func TestCleanupDropsOldInvites(t *testing.T) {
	app := usersApp(t)
	defer app.Cleanup()

	for _, c := range []struct {
		email string
		age   time.Duration
	}{
		{"old@example.com", 40 * 24 * time.Hour},
		{"recent@example.com", 24 * time.Hour},
	} {
		token, err := newInvite(app, c.email, "member")
		if err != nil {
			t.Fatal(err)
		}

		inv := findInvite(app, token)
		inv.Set("expires", time.Now().Add(-c.age))

		if err := app.Save(inv); err != nil {
			t.Fatal(err)
		}
	}

	cleanup(app)

	// Retention is 30 days: only the link that expired 40 days ago goes.
	expectCount("invites", 2)(t, app, nil)

	if _, err := app.FindFirstRecordByData("invites", "email", "old@example.com"); err == nil {
		t.Error("the link that expired 40 days ago is still there")
	}
}
