package main

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
)

// Every collection keeps PocketBase's default nil API rules, so only
// superusers can reach them through /api; the dashboard and /v1 read them in-process.
func init() {
	m.Register(createCollections, dropCollections, "1764720000_router_collections.go")
	m.Register(createUserCollections, dropUserCollections, "1764806400_router_users.go")
}

func createCollections(app core.App) error {
	providers := core.NewBaseCollection("providers")
	providers.Fields.Add(
		&core.TextField{Name: "name", Required: true},
		&core.JSONField{Name: "config", Hidden: true},
		&core.BoolField{Name: "enabled"},
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)

	providers.AddIndex("idx_providers_name", true, "name", "")

	if err := app.Save(providers); err != nil {
		return err
	}

	routes := core.NewBaseCollection("routes")
	routes.Fields.Add(
		&core.SelectField{Name: "capability", Values: capabilities, MaxSelect: 1, Required: true},
		&core.RelationField{
			Name:          "provider",
			CollectionId:  providers.Id,
			CascadeDelete: true,
			MaxSelect:     1,
			Required:      true,
		},
		&core.NumberField{Name: "priority", OnlyInt: true},
		&core.BoolField{Name: "enabled"},
	)

	routes.AddIndex("idx_routes_capability_provider", true, "capability, provider", "")

	if err := app.Save(routes); err != nil {
		return err
	}

	return createKeysAndLogs(app)
}

func createKeysAndLogs(app core.App) error {
	keys := core.NewBaseCollection("api_keys")
	keys.Fields.Add(
		&core.TextField{Name: "name", Required: true},
		&core.TextField{Name: "hash", Required: true, Hidden: true},
		&core.TextField{Name: "prefix"},
		&core.AutodateField{Name: "created", OnCreate: true},
	)

	keys.AddIndex("idx_api_keys_hash", true, "hash", "")

	if err := app.Save(keys); err != nil {
		return err
	}

	requests := core.NewBaseCollection("requests")
	requests.Fields.Add(
		&core.TextField{Name: "capability"},
		&core.TextField{Name: "provider"},
		&core.BoolField{Name: "ok"},
		&core.NumberField{Name: "status", OnlyInt: true},
		&core.NumberField{Name: "duration_ms", OnlyInt: true},
		&core.NumberField{Name: "failovers", OnlyInt: true},
		&core.TextField{Name: "error"},
		// The key's name, not a relation, so deleting a key keeps its history without rewriting every log row.
		&core.TextField{Name: "key"},
		&core.AutodateField{Name: "created", OnCreate: true},
	)

	requests.AddIndex("idx_requests_created", false, "created", "")

	if err := app.Save(requests); err != nil {
		return err
	}

	settings := core.NewBaseCollection("router_settings")
	settings.Fields.Add(
		&core.BoolField{Name: "fallback"},
		&core.NumberField{Name: "timeout", OnlyInt: true},
		&core.NumberField{Name: "long_timeout", OnlyInt: true},
		&core.NumberField{Name: "retention_days", OnlyInt: true},
	)

	return app.Save(settings)
}

// createUserCollections adds dashboard members and the setup links that let
// new users in. Members get their own collection rather than PocketBase's
// default "users", which anyone can sign up to through the API.
func createUserCollections(app core.App) error {
	members := core.NewAuthCollection("members")
	// Members sign in only through the dashboard's rate-limited /login, not PocketBase's auth API.
	members.PasswordAuth.Enabled = false
	members.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})

	if err := app.Save(members); err != nil {
		return err
	}

	invites := core.NewBaseCollection("invites")
	invites.Fields.Add(
		&core.EmailField{Name: "email", Required: true},
		&core.SelectField{Name: "role", Values: []string{"admin", "member"}, MaxSelect: 1, Required: true},
		&core.TextField{Name: "hash", Required: true, Hidden: true},
		&core.DateField{Name: "expires", Required: true},
		&core.AutodateField{Name: "created", OnCreate: true},
	)

	invites.AddIndex("idx_invites_hash", true, "hash", "")

	return app.Save(invites)
}

func dropUserCollections(app core.App) error {
	return dropNamed(app, "invites", "members")
}

func dropCollections(app core.App) error {
	return dropNamed(app, "router_settings", "requests", "api_keys", "routes", "providers")
}

// dropNamed deletes the named collections, skipping any that don't exist.
func dropNamed(app core.App, names ...string) error {
	for _, name := range names {
		c, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			continue
		}

		if err := app.Delete(c); err != nil {
			return err
		}
	}

	return nil
}
