package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// providerStat is one row of the overview's per-provider table.
type providerStat struct {
	Provider string  `db:"provider"`
	Total    int     `db:"total"`
	OK       int     `db:"ok"`
	AvgMS    float64 `db:"avg_ms"`
}

// Rate is the share of requests that succeeded, as a whole percentage.
func (s providerStat) Rate() int {
	if s.Total == 0 {
		return 0
	}

	return s.OK * 100 / s.Total
}

func overviewPage(e *core.RequestEvent) error {
	since := time.Now().UTC().Add(-24 * time.Hour).Format("2006-01-02 15:04:05.000Z")
	var stats []providerStat
	// A client that hung up (499) says nothing about the provider.
	err := e.App.DB().NewQuery(`
		SELECT provider, COUNT(*) AS total, SUM(ok) AS ok, AVG(duration_ms) AS avg_ms
		FROM requests WHERE created >= {:since} AND status != {:closed}
		GROUP BY provider ORDER BY total DESC`).
		Bind(dbx.Params{"since": since, "closed": statusClientClosed}).
		All(&stats)
	if err != nil {
		return err
	}

	recent, err := e.App.FindRecordsByFilter("requests", "", "-created", 15, 0)
	if err != nil {
		return err
	}

	providers, _ := e.App.CountRecords("providers")
	keys, _ := e.App.CountRecords("api_keys")
	total, ok := 0, 0
	for _, s := range stats {
		total += s.Total
		ok += s.OK
	}

	return render(e, "overview", view{
		"Stats":     stats,
		"Total":     total,
		"Failed":    total - ok,
		"Recent":    recent,
		"Providers": providers,
		"Keys":      keys,
		"BaseURL":   serverURL(e),
	})
}

// serverURL is how a client on the admin's side reaches this server.
func serverURL(e *core.RequestEvent) string {
	scheme := "http"
	if isHTTPS(e) {
		scheme = "https"
	}

	return scheme + "://" + e.Request.Host
}

// isHTTPS reports whether the browser reached the server over HTTPS, directly
// or through a reverse proxy that terminates TLS.
func isHTTPS(e *core.RequestEvent) bool {
	return e.IsTLS() || e.Request.Header.Get("X-Forwarded-Proto") == "https"
}

// providerView is one provider card on the providers page. Saved secrets are
// never sent back to the browser; Saved only says whether one is set.
type providerView struct {
	*providerDef
	Configured bool
	Enabled    bool
	Values     conf
	Saved      map[string]bool
	Msg        string
	Err        string
}

func newProviderView(def *providerDef, rec *core.Record) providerView {
	v := providerView{providerDef: def, Values: conf{}, Saved: map[string]bool{}}
	if rec == nil {
		return v
	}

	v.Configured, v.Enabled = true, rec.GetBool("enabled")
	c := providerConf(rec)
	for _, f := range def.Fields {
		if f.Secret {
			v.Saved[f.Key] = c[f.Key] != ""
			continue
		}

		v.Values[f.Key] = c[f.Key]
	}

	return v
}

// findProvider returns the saved record for a provider, or nil.
func findProvider(app core.App, name string) *core.Record {
	rec, err := app.FindFirstRecordByData("providers", "name", name)
	if err != nil {
		return nil
	}

	return rec
}

func providersPage(e *core.RequestEvent) error {
	// Set-up providers first; each card template reads its provider from .P.
	var configured, rest []view
	for _, def := range registry {
		v := newProviderView(def, findProvider(e.App, def.Name))
		if v.Configured {
			configured = append(configured, view{"P": v})
			continue
		}

		rest = append(rest, view{"P": v})
	}

	return render(e, "providers", view{"Providers": append(configured, rest...)})
}

// saveProvider stores a provider's fields from its card. A blank secret keeps
// the saved one, unless it's optional and "Remove the saved value" is ticked.
func saveProvider(e *core.RequestEvent) error {
	def := providerByName[e.Request.PathValue("name")]
	if def == nil {
		return e.NotFoundError("unknown provider", nil)
	}

	rec := findProvider(e.App, def.Name)
	if rec == nil {
		col, err := e.App.FindCollectionByNameOrId("providers")
		if err != nil {
			return err
		}

		rec = core.NewRecord(col)
		rec.Set("name", def.Name)
	}

	c := providerConf(rec)
	var missing []string
	for _, f := range def.Fields {
		v := strings.TrimSpace(e.Request.FormValue(f.Key))

		switch {
		case v != "" || !f.Secret:
			c[f.Key] = v
		case f.Optional && e.Request.FormValue("remove_"+f.Key) != "":
			delete(c, f.Key)
		}

		if !f.Optional && c[f.Key] == "" {
			missing = append(missing, f.Label)
		}
	}

	if len(missing) > 0 {
		v := newProviderView(def, findProvider(e.App, def.Name))
		v.Err = "Missing: " + strings.Join(missing, ", ")
		// Keep what was typed, except secrets, which are never sent back.
		for _, f := range def.Fields {
			if !f.Secret {
				v.Values[f.Key] = c[f.Key]
			}
		}

		return render(e, "provider_card", view{"P": v})
	}

	rec.Set("config", c)
	// A provider turns on when its keys are first saved; after that its switch decides.
	rec.Set("enabled", rec.IsNew() || e.Request.FormValue("enabled") != "")

	return saveAndRenderProvider(e, def, rec)
}

func saveAndRenderProvider(e *core.RequestEvent, def *providerDef, rec *core.Record) error {
	if err := e.App.Save(rec); err != nil {
		v := newProviderView(def, findProvider(e.App, def.Name))
		v.Err = err.Error()

		return render(e, "provider_card", view{"P": v})
	}

	v := newProviderView(def, rec)
	v.Msg = "Saved"

	return render(e, "provider_card", view{"P": v})
}

// setProviderEnabled saves a set-up provider's switch as soon as it flips.
// It sends back only the card's status badge, so unsaved fields keep what was typed.
func setProviderEnabled(e *core.RequestEvent) error {
	def := providerByName[e.Request.PathValue("name")]
	if def == nil {
		return e.NotFoundError("unknown provider", nil)
	}

	rec := findProvider(e.App, def.Name)
	if rec == nil {
		return e.BadRequestError("save the provider's keys first", nil)
	}

	rec.Set("enabled", e.Request.FormValue("enabled") != "")

	if err := e.App.Save(rec); err != nil {
		return err
	}

	return render(e, "provider_status", view{"P": newProviderView(def, rec)})
}

// deleteProvider removes a provider's keys; its routes go with it (cascade delete).
func deleteProvider(e *core.RequestEvent) error {
	def := providerByName[e.Request.PathValue("name")]
	if def == nil {
		return e.NotFoundError("unknown provider", nil)
	}

	if rec := findProvider(e.App, def.Name); rec != nil {
		if err := e.App.Delete(rec); err != nil {
			return err
		}
	}

	v := newProviderView(def, nil)
	v.Msg = "Removed"

	return render(e, "provider_card", view{"P": v})
}

// routeView is one row of a capability's routing list.
type routeView struct {
	ID              string
	Label           string
	Enabled         bool
	ProviderEnabled bool
	Streams         bool
	// Missing is the provider field this route waits for, if any.
	Missing string
}

// routeCard returns the template data for one capability's routing list.
func routeCard(app core.App, capability string) (view, error) {
	routes, err := routesFor(app, capability)
	if err != nil {
		return nil, err
	}

	var list []routeView
	for _, r := range routes {
		p := r.ExpandedOne("provider")
		if p == nil {
			continue // deleted since the query
		}

		def := providerByName[p.GetString("name")]
		if def == nil {
			continue
		}

		list = append(list, routeView{
			ID:              r.Id,
			Label:           def.Label,
			Enabled:         r.GetBool("enabled"),
			ProviderEnabled: p.GetBool("enabled"),
			Streams:         streams(def.New(conf{}), capability),
			Missing:         def.missing(providerConf(p), capability),
		})
	}

	return view{"Capability": capability, "Routes": list}, nil
}

func routingPage(e *core.RequestEvent) error {
	var cards []view
	for _, c := range capabilities {
		card, err := routeCard(e.App, c)
		if err != nil {
			return err
		}

		cards = append(cards, card)
	}

	s, _ := loadSettings(e.App)

	return render(e, "routing", view{"Cards": cards, "Fallback": s.Fallback})
}

func renderRouteCard(e *core.RequestEvent, capability string) error {
	card, err := routeCard(e.App, capability)
	if err != nil {
		return err
	}

	return render(e, "route_card", card)
}

func moveRouteHandler(e *core.RequestEvent) error {
	dir := 1
	if e.Request.FormValue("dir") == "up" {
		dir = -1
	}

	capability, err := moveRoute(e.App, e.Request.PathValue("id"), dir)
	if err != nil {
		return err
	}

	return renderRouteCard(e, capability)
}

func toggleRoute(e *core.RequestEvent) error {
	r, err := e.App.FindRecordById("routes", e.Request.PathValue("id"))
	if err != nil {
		return err
	}

	r.Set("enabled", !r.GetBool("enabled"))

	if err := e.App.Save(r); err != nil {
		return err
	}

	return renderRouteCard(e, r.GetString("capability"))
}

// playgroundKey is the key name the request log shows for playground runs.
const playgroundKey = "playground"

func keysPage(e *core.RequestEvent) error {
	return renderKeys(e, "keys", view{})
}

// renderKeys renders the keys page or its list. data carries an error, or
// as Created a key just made, shown this once because only its hash is stored.
func renderKeys(e *core.RequestEvent, name string, data view) error {
	keys, err := e.App.FindRecordsByFilter("api_keys", "", "-created", 0, 0)
	if err != nil {
		return err
	}

	data["Keys"] = keys
	data["BaseURL"] = serverURL(e)

	return render(e, name, data)
}

func createKey(e *core.RequestEvent) error {
	name := strings.TrimSpace(e.Request.FormValue("name"))
	if name == "" {
		name = "Untitled"
	}

	// The request log couldn't tell this key's calls from playground runs.
	if strings.EqualFold(name, playgroundKey) {
		msg := `"` + name + `" is reserved for playground runs. Pick another name.`
		return renderKeys(e, "key_list", view{"Error": msg})
	}

	col, err := e.App.FindCollectionByNameOrId("api_keys")
	if err != nil {
		return err
	}

	key := newKey()
	r := core.NewRecord(col)
	r.Set("name", name)
	r.Set("hash", hashKey(key))
	r.Set("prefix", key[:10])

	if err := e.App.Save(r); err != nil {
		return err
	}

	return renderKeys(e, "key_list", view{"Created": key})
}

func deleteKey(e *core.RequestEvent) error {
	r, err := e.App.FindRecordById("api_keys", e.Request.PathValue("id"))
	if err != nil {
		return err
	}

	if err := e.App.Delete(r); err != nil {
		return err
	}

	return renderKeys(e, "key_list", view{})
}

// playgroundProvider is a provider the playground can pin a run to. Serves
// lists the endpoints it can take, space-separated for the page's script.
type playgroundProvider struct {
	*providerDef
	Serves string
}

func playgroundPage(e *core.RequestEvent) error {
	// Asks candidates, so the list holds only what the router accepts for a pinned run.
	serves := map[string][]string{}
	for _, c := range capabilities {
		cands, err := candidates(e.App, c, "")
		if err != nil {
			return err
		}

		for _, cand := range cands {
			serves[cand.name] = append(serves[cand.name], c)
		}
	}

	var providers []playgroundProvider
	for _, def := range registry {
		if s := serves[def.Name]; s != nil {
			providers = append(providers, playgroundProvider{def, strings.Join(s, " ")})
		}
	}

	return render(e, "playground", view{"Capabilities": capabilities, "Providers": providers})
}

// playgroundSubmit runs a request through the router from the dashboard, without an API key.
func playgroundSubmit(e *core.RequestEvent) error {
	f := e.Request.FormValue
	capability := f("capability")
	if calls[capability] == nil {
		return e.BadRequestError("unknown capability", nil)
	}

	input := strings.TrimSpace(f("input"))
	req := apiRequest{Query: input, URL: input, Limit: atoiOr(f("limit"), 0), Provider: f("provider")}
	if msg := validate(capability, req); msg != "" {
		return render(e, "playground_result", view{"Status": http.StatusBadRequest, "Res": apiResponse{Error: msg}})
	}

	s, _ := loadSettings(e.App)
	extendDeadlines(e, s.timeoutFor(capability))
	start := time.Now()
	res, status := route(e.Request.Context(), e.App, s, apiCall{capability: capability, req: req, key: playgroundKey})

	return render(e, "playground_result", view{
		"Status": status,
		"Res":    res,
		"Took":   time.Since(start).Round(time.Millisecond),
		"Curl":   playgroundCurl(serverURL(e), capability, req),
	})
}

// playgroundCurl is the curl command that sends req to the /v1 API, so a
// playground run can be repeated from a shell.
func playgroundCurl(baseURL, capability string, req apiRequest) string {
	body := struct {
		Query    string `json:"query,omitempty"`
		URL      string `json:"url,omitempty"`
		Limit    int    `json:"limit,omitempty"`
		Provider string `json:"provider,omitempty"`
	}{Limit: req.Limit, Provider: req.Provider}

	if capability == "scrape" || capability == "crawl" {
		body.URL = req.URL
	} else {
		body.Query = req.Query
	}

	b, _ := json.Marshal(body)

	// The body sits in single quotes, where the shell only needs ' itself escaped.
	return "curl " + baseURL + "/v1/" + capability + " \\\n" +
		"  -H \"Authorization: Bearer $AMI_KEY\" \\\n" +
		"  -H \"Content-Type: application/json\" \\\n" +
		"  -d '" + strings.ReplaceAll(string(b), "'", `'\''`) + "'"
}
