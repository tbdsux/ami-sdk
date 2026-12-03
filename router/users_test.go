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

	user, err := acceptInvite(app, findInvite(app, token), "first-password")
	if err != nil {
		t.Fatal(err)
	}

	set, reusable := user.ValidatePassword("first-password"), findInvite(app, token) != nil
	if user.Collection().Name != "members" || !set || reusable {
		t.Errorf("invite: account in %q, password set %v, link reusable %v", user.Collection().Name, set, reusable)
	}

	token, _ = newInvite(app, "new@example.com", "member")
	again, err := acceptInvite(app, findInvite(app, token), "second-password")
	if err != nil || again.Id != user.Id || !again.ValidatePassword("second-password") {
		t.Errorf("reset: err %v, same account %v", err, again != nil && again.Id == user.Id)
	}

	// The admin account appeared after a member link was made for its email.
	token, _ = newInvite(app, "admin@example.com", "member")
	if _, err := acceptInvite(app, findInvite(app, token), "taken-over"); !errors.Is(err, errRoleChanged) {
		t.Errorf("member link for an admin: err %v, want errRoleChanged", err)
	}

	inv := findInvite(app, token)
	inv.Set("expires", time.Now().Add(-time.Minute))

	if err := app.Save(inv); err != nil || findInvite(app, token) != nil {
		t.Errorf("expired link still works (save err %v)", err)
	}
}
