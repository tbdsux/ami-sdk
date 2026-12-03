package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"html/template"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"
)

//go:embed templates
var templateFS embed.FS

// navLinks are the dashboard's sidebar links: path, label, then the name of
// its icon in the "icon" template.
var navLinks = [][3]string{
	{"/", "Overview", "dashboard-square-01"},
	{"/providers", "Providers", "plug-socket"},
	{"/routing", "Routing", "route-01"},
	{"/keys", "API keys", "key-01"},
	{"/playground", "Playground", "test-tube-01"},
}

// adminLinks follow navLinks for admins only.
var adminLinks = [][3]string{
	{"/users", "Users", "user-multiple"},
	{"/settings", "Settings", "settings-01"},
}

var tmpl = template.Must(template.New("").Funcs(template.FuncMap{
	"links": func(admin bool) [][3]string {
		if admin {
			return append(slices.Clip(navLinks), adminLinks...)
		}

		return navLinks
	},
	"inc":  func(i int) int { return i + 1 },
	"when": func(d types.DateTime) string { return d.Time().Local().Format("Jan 2 15:04:05") },
	"pretty": func(v any) string {
		b, _ := json.MarshalIndent(v, "", "  ")
		return string(b)
	},
}).ParseFS(templateFS, "templates/*.html"))

const sessionCookie = "ami_session"

// view is the data a template gets.
type view map[string]any

// render runs a template. Full pages get the app name and the signed-in
// user's role for the layout.
func render(e *core.RequestEvent, name string, data view) error {
	if data == nil {
		data = view{}
	}

	data["AppName"] = e.App.Settings().Meta.AppName
	data["Path"] = e.Request.URL.Path
	data["Admin"] = e.Auth != nil && e.Auth.IsSuperuser()

	if e.Auth != nil {
		data["Account"] = e.Auth.Email()
	}

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		return err
	}

	return e.HTML(http.StatusOK, buf.String())
}

// redirect sends the browser to url. htmx requests get HX-Redirect, so the
// whole page changes instead of the swapped fragment.
func redirect(e *core.RequestEvent, url string) error {
	if e.Request.Header.Get("HX-Request") != "" {
		e.Response.Header().Set("HX-Redirect", url)
		return e.NoContent(http.StatusNoContent)
	}

	return e.Redirect(http.StatusSeeOther, url)
}

// requireUser lets only a signed-in admin or member through, and sends
// everyone to setup until an admin exists.
func requireUser(e *core.RequestEvent) error {
	if needsSetup(e.App) {
		return redirect(e, "/setup")
	}

	user := sessionUser(e)
	if user == nil {
		return redirect(e, "/login")
	}

	e.Auth = user

	return e.Next()
}

// requireSuperuser keeps members out of user management and the router settings.
func requireSuperuser(e *core.RequestEvent) error {
	if !e.Auth.IsSuperuser() {
		return e.ForbiddenError("only admins can do this", nil)
	}

	return e.Next()
}

// sessionUser returns the admin or member whose token is in the session cookie,
// or nil. Accounts in any other auth collection, like PocketBase's public
// "users", never get in.
func sessionUser(e *core.RequestEvent) *core.Record {
	c, err := e.Request.Cookie(sessionCookie)
	if err != nil {
		return nil
	}

	rec, err := e.App.FindAuthRecordByToken(c.Value, core.TokenTypeAuth)
	if err != nil || rec.Email() == core.DefaultInstallerEmail {
		return nil
	}

	if !rec.IsSuperuser() && rec.Collection().Name != "members" {
		return nil
	}

	return rec
}

// startSession signs user in and opens the dashboard.
func startSession(e *core.RequestEvent, user *core.Record) error {
	if err := setSession(e, user); err != nil {
		return err
	}

	return redirect(e, "/")
}

// setSession sets the cookie holding user's PocketBase auth token.
// SameSite=Lax keeps other sites from posting to the dashboard with it.
func setSession(e *core.RequestEvent, user *core.Record) error {
	token, err := user.NewAuthToken()
	if err != nil {
		return err
	}

	e.SetCookie(&http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(user.Collection().AuthToken.Duration),
		HttpOnly: true,
		Secure:   isHTTPS(e),
		SameSite: http.SameSiteLaxMode,
	})

	return nil
}

func logout(e *core.RequestEvent) error {
	e.SetCookie(&http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1, HttpOnly: true})
	return redirect(e, "/login")
}

func loginPage(e *core.RequestEvent) error {
	if needsSetup(e.App) {
		return redirect(e, "/setup")
	}

	return render(e, "login", nil)
}

func loginSubmit(e *core.RequestEvent) error {
	email := strings.TrimSpace(e.Request.FormValue("email"))
	user := findUser(e.App, email)
	if user == nil || !user.ValidatePassword(e.Request.FormValue("password")) {
		return render(e, "login", view{"Error": "Wrong email or password.", "Email": email})
	}

	return startSession(e, user)
}

// installerToken reports whether token belongs to PocketBase's installer account.
func installerToken(app core.App, token string) bool {
	rec, err := app.FindAuthRecordByToken(token, core.TokenTypeAuth)
	return err == nil && rec.IsSuperuser() && rec.Email() == core.DefaultInstallerEmail
}

func setupPage(e *core.RequestEvent) error {
	if !needsSetup(e.App) {
		return redirect(e, "/login")
	}

	return render(e, "setup", view{
		"Token":    e.Request.URL.Query().Get("token"),
		"Settings": defaultSettings,
		"Name":     "AMI Router",
	})
}

// setupSubmit creates the first admin and saves the starting settings.
func setupSubmit(e *core.RequestEvent) error {
	if !needsSetup(e.App) {
		return redirect(e, "/login")
	}

	f := e.Request.FormValue
	name, s := parseSettings(e.Request)
	data := view{"Token": f("token"), "Email": f("email"), "Settings": s, "Name": name}

	switch {
	case !installerToken(e.App, f("token")):
		data["Error"] = "The setup link is invalid or expired. Restart the server to print a new one."
	case f("password") != f("confirm"):
		data["Error"] = "The passwords don't match."
	}

	if data["Error"] != nil {
		return render(e, "setup", data)
	}

	admin, err := createAdmin(e.App, strings.TrimSpace(f("email")), f("password"), name, s)
	if err != nil {
		data["Error"] = err.Error()
		return render(e, "setup", data)
	}

	return startSession(e, admin)
}

// createAdmin saves the first superuser and the settings chosen at setup.
// PocketBase deletes its installer account once a real superuser exists.
func createAdmin(app core.App, email, password, name string, s settings) (*core.Record, error) {
	col, err := app.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		return nil, err
	}

	admin := core.NewRecord(col)
	admin.SetEmail(email)
	admin.SetPassword(password)

	if err := app.Save(admin); err != nil {
		return nil, err
	}

	if err := saveSettings(app, s); err != nil {
		return nil, err
	}

	ps, err := app.Settings().Clone()
	if err != nil {
		return nil, err
	}

	ps.Meta.AppName = name
	// The dashboard login doesn't go through PocketBase's auth API, so it needs its own limit.
	ps.RateLimits.Enabled = true
	ps.RateLimits.Rules = append(ps.RateLimits.Rules, core.RateLimitRule{
		Label:       "POST /login",
		MaxRequests: 5,
		Duration:    60,
	})

	return admin, app.Save(ps)
}

// parseSettings reads the settings form shared by setup and the settings page.
func parseSettings(r *http.Request) (string, settings) {
	name := strings.TrimSpace(r.FormValue("app_name"))
	if name == "" {
		name = "AMI Router"
	}

	return name, settings{
		Fallback:      r.FormValue("fallback") != "",
		Timeout:       atoiOr(r.FormValue("timeout"), defaultSettings.Timeout),
		LongTimeout:   atoiOr(r.FormValue("long_timeout"), defaultSettings.LongTimeout),
		RetentionDays: atoiOr(r.FormValue("retention_days"), defaultSettings.RetentionDays),
	}
}

// atoiOr parses a positive number, or returns def.
func atoiOr(s string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return def
	}

	return n
}

func settingsPage(e *core.RequestEvent) error {
	s, _ := loadSettings(e.App)
	return render(e, "settings", view{"Settings": s, "Name": e.App.Settings().Meta.AppName})
}

func settingsSubmit(e *core.RequestEvent) error {
	name, s := parseSettings(e.Request)
	data := view{"Settings": s, "Name": name}

	if err := saveSettings(e.App, s); err != nil {
		data["Error"] = err.Error()
		return render(e, "settings", data)
	}

	ps, err := e.App.Settings().Clone()
	if err != nil {
		return err
	}

	ps.Meta.AppName = name
	if err := e.App.Save(ps); err != nil {
		data["Error"] = err.Error()
		return render(e, "settings", data)
	}

	data["Saved"] = time.Now().Format("15:04:05")

	return render(e, "settings", data)
}
