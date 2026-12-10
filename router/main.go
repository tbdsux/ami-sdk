// Command router serves one API in front of every ami-sdk provider: it tries
// providers in the priority order set in its dashboard and falls back to the
// next one when a call fails. Provider keys, router API keys and request logs
// are stored in PocketBase.
package main

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/osutils"
	"github.com/pocketbase/pocketbase/tools/router"
)

func main() {
	app := pocketbase.New()
	register(app)

	if err := app.Start(); err != nil {
		log.Fatal(err)
	}
}

// register binds the router's hooks, jobs and routes to app.
func register(app core.App) {
	app.OnRecordAfterCreateSuccess("providers").BindFunc(addRoutes)
	app.Cron().MustAdd("ami_cleanup", "0 3 * * *", func() { cleanup(app) })
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.InstallerFunc = printSetupURL
		bindRoutes(se.Router)

		// PocketBase names a new app "Acme". Until setup saves a name, show the router's own.
		if needsSetup(se.App) {
			se.App.Settings().Meta.AppName = defaultAppName
		}

		return se.Next()
	})
}

func bindRoutes(r *router.Router[*core.RequestEvent]) {
	v1 := r.Group("/v1")
	v1.BindFunc(requireKey)
	v1.GET("/providers", handleProviders)
	v1.POST("/{capability}", handleAPI)

	r.GET("/favicon.svg", func(e *core.RequestEvent) error {
		return e.Blob(http.StatusOK, "image/svg+xml", favicon)
	})

	// Not on /v1: API clients send a key, not a cookie, and aren't browsers.
	pages := r.Group("")
	pages.BindFunc(withCSP, requireSameOrigin)
	pages.GET("/setup", setupPage)
	pages.POST("/setup", setupSubmit)
	pages.GET("/login", loginPage)
	pages.POST("/login", loginSubmit)
	pages.POST("/logout", logout)
	pages.GET("/invite/{token}", invitePage)
	pages.POST("/invite/{token}", inviteSubmit)

	d := pages.Group("")
	d.BindFunc(requireUser)
	d.GET("/{$}", overviewPage)
	d.GET("/providers", providersPage)
	d.POST("/providers/{name}", saveProvider)
	d.POST("/providers/{name}/enabled", setProviderEnabled)
	d.DELETE("/providers/{name}", deleteProvider)
	d.GET("/routing", routingPage)
	d.POST("/routing/{id}/move", moveRouteHandler)
	d.POST("/routing/{id}/toggle", toggleRoute)
	d.GET("/keys", keysPage)
	d.POST("/keys", createKey)
	d.DELETE("/keys/{id}", deleteKey)
	d.GET("/playground", playgroundPage)
	d.POST("/playground", playgroundSubmit)
	d.GET("/account", accountPage)
	d.POST("/account", accountSubmit)

	admin := d.Group("")
	admin.BindFunc(requireSuperuser)
	admin.GET("/settings", settingsPage)
	admin.POST("/settings", settingsSubmit)
	admin.GET("/users", usersPage)
	admin.POST("/users", createInvite)
	admin.DELETE("/users/{role}/{id}", deleteUser)
	admin.DELETE("/invites/{id}", deleteInvite)
}

// printSetupURL replaces PocketBase's installer. It prints, and opens, a
// one-time link to the router's setup page, signed with the token of the
// temporary installer account PocketBase creates on first start.
func printSetupURL(app core.App, installer *core.Record, baseURL string) error {
	token, err := installer.NewStaticAuthToken(30 * time.Minute)
	if err != nil {
		return err
	}

	// In a container the server listens on 0.0.0.0, which browsers won't open.
	host := strings.Replace(strings.TrimRight(baseURL, "/"), "://0.0.0.0", "://localhost", 1)
	url := host + "/setup?token=" + token
	_ = osutils.LaunchURL(url)
	fmt.Printf("\nOpen this link to create the admin account (valid for 30 minutes):\n%s\n\n", url)

	return nil
}
