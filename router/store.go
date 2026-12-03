package main

import (
	"fmt"
	"slices"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// settings are the router options saved in the router_settings collection.
type settings struct {
	Fallback      bool
	Timeout       int // seconds, for search, scrape and answer
	LongTimeout   int // seconds, for crawl and research
	RetentionDays int
}

var defaultSettings = settings{Fallback: true, Timeout: 120, LongTimeout: 600, RetentionDays: 30}

const defaultAppName = "AMI Router"

// timeoutFor returns how long a call to capability may take.
func (s settings) timeoutFor(capability string) time.Duration {
	if capability == "crawl" || capability == "research" {
		return time.Duration(s.LongTimeout) * time.Second
	}

	return time.Duration(s.Timeout) * time.Second
}

// loadSettings returns the saved settings and their record, or the defaults
// and nil when none are saved yet.
func loadSettings(app core.App) (settings, *core.Record) {
	recs, err := app.FindAllRecords("router_settings")
	if err != nil || len(recs) == 0 {
		return defaultSettings, nil
	}

	r := recs[0]

	// A timeout set to 0 in the PocketBase admin would fail every call at once.
	return settings{
		Fallback:      r.GetBool("fallback"),
		Timeout:       positiveOr(r.GetInt("timeout"), defaultSettings.Timeout),
		LongTimeout:   positiveOr(r.GetInt("long_timeout"), defaultSettings.LongTimeout),
		RetentionDays: r.GetInt("retention_days"),
	}, r
}

func positiveOr(n, def int) int {
	if n <= 0 {
		return def
	}

	return n
}

// saveSettings stores s in the single router_settings record, creating it on first save.
func saveSettings(app core.App, s settings) error {
	_, r := loadSettings(app)
	if r == nil {
		col, err := app.FindCollectionByNameOrId("router_settings")
		if err != nil {
			return err
		}

		r = core.NewRecord(col)
	}

	r.Set("fallback", s.Fallback)
	r.Set("timeout", s.Timeout)
	r.Set("long_timeout", s.LongTimeout)
	r.Set("retention_days", s.RetentionDays)

	return app.Save(r)
}

// needsSetup reports whether no admin exists yet, not counting PocketBase's
// temporary installer account.
func needsSetup(app core.App) bool {
	n, err := app.CountRecords(
		core.CollectionNameSuperusers,
		dbx.Not(dbx.HashExp{"email": core.DefaultInstallerEmail}),
	)

	return err == nil && n == 0
}

// providerConf reads a provider record's saved fields.
func providerConf(p *core.Record) conf {
	c := conf{}
	if err := p.UnmarshalJSONField("config", &c); err != nil {
		return conf{}
	}

	return c
}

// candidates returns clients for the enabled providers routed to capability,
// in priority order. When only is set, it keeps just that provider.
func candidates(app core.App, capability, only string) ([]candidate, error) {
	routes, err := app.FindRecordsByFilter(
		"routes",
		"capability = {:c} && enabled = true && provider.enabled = true",
		"priority,id", // the order the Routing page shows
		0,
		0,
		dbx.Params{"c": capability},
	)
	if err != nil {
		return nil, err
	}

	if errs := app.ExpandRecords(routes, []string{"provider"}, nil); len(errs) > 0 {
		return nil, fmt.Errorf("expand route providers: %v", errs)
	}

	var out []candidate
	for _, r := range routes {
		p := r.ExpandedOne("provider")
		if p == nil {
			continue // deleted since the query
		}

		// Checked here rather than when routes are made, so filling in the field later is enough.
		def, c := providerByName[p.GetString("name")], providerConf(p)
		if def == nil || (only != "" && def.Name != only) || def.missing(c, capability) != "" {
			continue
		}

		out = append(out, candidate{name: def.Name, client: def.New(c)})
	}

	return out, nil
}

// addRoutes routes a new provider to every capability it supports, after the
// providers already there.
func addRoutes(e *core.RecordEvent) error {
	def := providerByName[e.Record.GetString("name")]
	if def == nil {
		return e.Next()
	}

	col, err := e.App.FindCollectionByNameOrId("routes")
	if err != nil {
		return err
	}

	for _, c := range def.Caps {
		// Not a count: a removed provider leaves a gap, and the count would collide with the last route.
		var n int
		err := e.App.DB().Select("COALESCE(MAX([[priority]]) + 1, 0)").
			From("routes").
			Where(dbx.HashExp{"capability": c}).
			Row(&n)
		if err != nil {
			return err
		}

		r := core.NewRecord(col)
		r.Set("capability", c)
		r.Set("provider", e.Record.Id)
		r.Set("priority", n)
		r.Set("enabled", true)

		if err := e.App.Save(r); err != nil {
			return err
		}
	}

	return e.Next()
}

// routesFor returns capability's routes in priority order, with their providers expanded.
func routesFor(app core.App, capability string) ([]*core.Record, error) {
	routes, err := app.FindRecordsByFilter(
		"routes",
		"capability = {:c}",
		"priority,id",
		0,
		0,
		dbx.Params{"c": capability},
	)
	if err != nil {
		return nil, err
	}

	if errs := app.ExpandRecords(routes, []string{"provider"}, nil); len(errs) > 0 {
		return nil, fmt.Errorf("expand route providers: %v", errs)
	}

	return routes, nil
}

// moveRoute swaps a route with its neighbour (dir -1 moves it up, +1 down),
// then renumbers the whole list so gaps left by removed providers go away.
// It returns the route's capability. The list is read in the transaction, so
// two moves at once can't renumber from the same stale order.
func moveRoute(app core.App, id string, dir int) (capability string, err error) {
	err = app.RunInTransaction(func(tx core.App) error {
		route, err := tx.FindRecordById("routes", id)
		if err != nil {
			return err
		}

		capability = route.GetString("capability")
		list, err := routesFor(tx, capability)
		if err != nil {
			return err
		}

		i := slices.IndexFunc(list, func(r *core.Record) bool { return r.Id == id })
		if j := i + dir; i >= 0 && j >= 0 && j < len(list) {
			list[i], list[j] = list[j], list[i]
		}

		for n, r := range list {
			r.Set("priority", n)

			if err := tx.Save(r); err != nil {
				return err
			}
		}

		return nil
	})

	return capability, err
}

// cleanup deletes request logs older than the retention setting, and setup
// links that expired that long ago.
func cleanup(app core.App) {
	s, _ := loadSettings(app)
	if s.RetentionDays <= 0 {
		return
	}

	cutoff := time.Now().UTC().AddDate(0, 0, -s.RetentionDays).Format("2006-01-02 15:04:05.000Z")
	for _, q := range []string{
		"DELETE FROM requests WHERE created < {:cutoff}",
		"DELETE FROM invites WHERE expires < {:cutoff}",
	} {
		_, err := app.DB().NewQuery(q).Bind(dbx.Params{"cutoff": cutoff}).Execute()
		if err != nil {
			app.Logger().Warn("ami: clean up old records", "query", q, "error", err)
		}
	}
}
