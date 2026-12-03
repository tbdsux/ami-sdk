package main

import (
	"errors"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/security"
)

// inviteTTL is how long a setup link works.
const inviteTTL = 7 * 24 * time.Hour

// roles maps each dashboard role to the auth collection its accounts live in.
// Admins are PocketBase superusers. Members can't manage users or settings,
// or open the PocketBase admin.
var roles = map[string]string{
	"admin":  core.CollectionNameSuperusers,
	"member": "members",
}

// errNoInvite means the setup link expired, or was used, replaced or revoked.
var errNoInvite = errors.New("invite not found")

// errRoleChanged means the invited email got an account with another role
// after the link was made, e.g. in the PocketBase admin.
var errRoleChanged = errors.New("invite role doesn't match the account")

// roleOf returns the role of an account findUser returned.
func roleOf(user *core.Record) string {
	if user.IsSuperuser() {
		return "admin"
	}

	return "member"
}

// findUser returns the admin or member with email, ignoring case, or nil.
// PocketBase's temporary installer account doesn't count.
func findUser(app core.App, email string) *core.Record {
	if email == "" || reservedEmail(email) {
		return nil
	}

	// Not FindAuthRecordByEmail: it matches case-sensitively, and an account
	// made in the PocketBase admin keeps the capitals it was typed with.
	match := dbx.NewExp("[[email]] = {:email} COLLATE NOCASE", dbx.Params{"email": email})
	for _, col := range []string{core.CollectionNameSuperusers, "members"} {
		rec := &core.Record{}
		if err := app.RecordQuery(col).AndWhere(match).Limit(1).One(rec); err == nil {
			return rec
		}
	}

	return nil
}

// reservedEmail reports whether email is PocketBase's installer address. An
// account with it could never sign in, and would make setup start over.
func reservedEmail(email string) bool {
	return strings.EqualFold(email, core.DefaultInstallerEmail)
}

// newInvite makes a setup link for email and returns its token, which is shown
// once because only its hash is stored. Any earlier link for email stops working.
func newInvite(app core.App, email, role string) (string, error) {
	col, err := app.FindCollectionByNameOrId("invites")
	if err != nil {
		return "", err
	}

	token := security.RandomString(40)
	inv := core.NewRecord(col)
	inv.Set("email", email)
	inv.Set("role", role)
	inv.Set("hash", hashKey(token))
	inv.Set("expires", time.Now().Add(inviteTTL))

	return token, app.RunInTransaction(func(tx core.App) error {
		if err := deleteInvites(tx, email); err != nil {
			return err
		}

		return tx.Save(inv)
	})
}

// deleteInvites revokes every setup link for email.
func deleteInvites(app core.App, email string) error {
	_, err := app.DB().Delete("invites", dbx.HashExp{"email": strings.ToLower(email)}).Execute()
	return err
}

// findInvite returns the unexpired invite for token, or nil.
func findInvite(app core.App, token string) *core.Record {
	inv, err := app.FindFirstRecordByData("invites", "hash", hashKey(token))
	if err != nil || inv.GetDateTime("expires").Time().Before(time.Now()) {
		return nil
	}

	return inv
}

// acceptInvite sets password on the account token's invite is for, creating
// it first for a new user, and uses the invite up. The lookups run in the
// transaction, so a second accept, a revoke or an account change at the same
// time can't land between the checks and the writes.
func acceptInvite(app core.App, token, password string) (*core.Record, error) {
	var user *core.Record
	err := app.RunInTransaction(func(tx core.App) error {
		inv := findInvite(tx, token)
		if inv == nil {
			return errNoInvite
		}

		email, role := inv.GetString("email"), inv.GetString("role")
		user = findUser(tx, email)

		switch {
		case user == nil:
			col, err := tx.FindCollectionByNameOrId(roles[role])
			if err != nil {
				return err
			}

			user = core.NewRecord(col)
			user.SetEmail(email)
		case roleOf(user) != role:
			// A member link must never reset an admin's password.
			return errRoleChanged
		}

		user.SetPassword(password)

		if err := tx.Save(user); err != nil {
			return err
		}

		return tx.Delete(inv)
	})
	if err != nil {
		return nil, err
	}

	return user, nil
}

func usersPage(e *core.RequestEvent) error {
	return renderUsers(e, "users", view{"Role": "member"})
}

// renderUsers renders the users page or its body. data carries the invite
// form's values and a new link or an error.
func renderUsers(e *core.RequestEvent, name string, data view) error {
	admins, err := e.App.FindRecordsByFilter(
		core.CollectionNameSuperusers,
		"email != {:installer}",
		"created",
		0,
		0,
		dbx.Params{"installer": core.DefaultInstallerEmail},
	)
	if err != nil {
		return err
	}

	members, err := e.App.FindRecordsByFilter("members", "", "created", 0, 0)
	if err != nil {
		return err
	}

	invites, err := e.App.FindRecordsByFilter("invites", "", "-created", 0, 0)
	if err != nil {
		return err
	}

	data["Users"] = append(admins, members...)
	data["Invites"] = invites
	data["Me"] = e.Auth.Id
	data["Now"] = time.Now()

	return render(e, name, data)
}

// createInvite makes a setup link: an invite for a new email, or a password
// reset for an existing account of the same role.
func createInvite(e *core.RequestEvent) error {
	email := strings.ToLower(strings.TrimSpace(e.Request.FormValue("email")))
	role := e.Request.FormValue("role")
	data := view{"Email": email, "Role": role}
	user := findUser(e.App, email)

	switch {
	case roles[role] == "":
		data["Error"] = "Pick a role."
	case reservedEmail(email):
		data["Error"] = email + " is reserved by PocketBase."
	case user != nil && roleOf(user) != role:
		data["Error"] = email + " already has an account with the " + roleOf(user) +
			" role. Remove it first to change the role."
	}

	if data["Error"] != nil {
		return renderUsers(e, "users_body", data)
	}

	token, err := newInvite(e.App, email, role)
	if err != nil {
		data["Error"] = err.Error()
		return renderUsers(e, "users_body", data)
	}

	return renderUsers(e, "users_body", view{
		"Role":    "member",
		"Link":    serverURL(e) + "/invite/" + token,
		"LinkFor": email,
		"Reset":   user != nil,
	})
}

// deleteUser removes an account and any setup link for it, so a pending
// password reset can't bring it back.
func deleteUser(e *core.RequestEvent) error {
	col := roles[e.Request.PathValue("role")]
	if col == "" {
		return e.NotFoundError("unknown role", nil)
	}

	user, err := e.App.FindRecordById(col, e.Request.PathValue("id"))
	if err != nil {
		return e.NotFoundError("unknown user", err)
	}

	if user.IsSuperuser() && user.Id == e.Auth.Id {
		return e.ForbiddenError("you can't remove your own account", nil)
	}

	err = e.App.RunInTransaction(func(tx core.App) error {
		if err := deleteInvites(tx, user.Email()); err != nil {
			return err
		}

		return tx.Delete(user)
	})
	if err != nil {
		return err
	}

	return renderUsers(e, "users_body", view{"Role": "member"})
}

func deleteInvite(e *core.RequestEvent) error {
	inv, err := e.App.FindRecordById("invites", e.Request.PathValue("id"))
	if err != nil {
		return e.NotFoundError("unknown invite", err)
	}

	if err := e.App.Delete(inv); err != nil {
		return err
	}

	return renderUsers(e, "users_body", view{"Role": "member"})
}

// invitePage is where a setup link lands: the new user, or one resetting
// their password, picks a password.
func invitePage(e *core.RequestEvent) error {
	return render(e, "invite", inviteView(e.App, findInvite(e.App, e.Request.PathValue("token"))))
}

func inviteView(app core.App, inv *core.Record) view {
	if inv == nil {
		return view{}
	}

	email := inv.GetString("email")

	return view{"Email": email, "Role": inv.GetString("role"), "Reset": findUser(app, email) != nil}
}

// inviteSubmit sets the password from a setup link and signs the user in.
func inviteSubmit(e *core.RequestEvent) error {
	token := e.Request.PathValue("token")
	// Only for the page; acceptInvite checks the link again in its transaction.
	inv := findInvite(e.App, token)
	data := inviteView(e.App, inv)

	if inv == nil {
		return render(e, "invite", data)
	}

	if e.Request.FormValue("password") != e.Request.FormValue("confirm") {
		data["Error"] = "The passwords don't match."
		return render(e, "invite", data)
	}

	user, err := acceptInvite(e.App, token, e.Request.FormValue("password"))

	switch {
	case errors.Is(err, errNoInvite):
		return render(e, "invite", view{})
	case errors.Is(err, errRoleChanged):
		data["Error"] = "This link no longer matches the account. Ask an admin for a new one."
	case err != nil:
		data["Error"] = err.Error()
	}

	if data["Error"] != nil {
		return render(e, "invite", data)
	}

	return startSession(e, user)
}

func accountPage(e *core.RequestEvent) error {
	return renderAccount(e, view{"Email": e.Auth.Email()})
}

func renderAccount(e *core.RequestEvent, data view) error {
	data["Role"] = roleOf(e.Auth)
	return render(e, "account", data)
}

// accountSubmit saves the signed-in user's email and, when one is given, a new
// password. Saving needs the current password and signs the user out
// everywhere else, so this browser gets a fresh cookie.
func accountSubmit(e *core.RequestEvent) error {
	f := e.Request.FormValue
	user := e.Auth
	old := user.Email()
	email := strings.ToLower(strings.TrimSpace(f("email")))
	data := view{"Email": email}

	switch {
	case !user.ValidatePassword(f("current")):
		data["Error"] = "Your current password is wrong."
	case reservedEmail(email):
		data["Error"] = email + " is reserved by PocketBase."
	case !strings.EqualFold(email, old) && findUser(e.App, email) != nil:
		data["Error"] = "Another account already uses " + email + "."
	case f("password") != f("confirm"):
		data["Error"] = "The new passwords don't match."
	}

	if data["Error"] != nil {
		return renderAccount(e, data)
	}

	if !strings.EqualFold(email, old) {
		user.SetEmail(email)
	}

	if f("password") != "" {
		user.SetPassword(f("password"))
	}

	// A pending setup link for the old email would otherwise recreate that
	// account, and one for the new email would reset this account's password.
	err := e.App.RunInTransaction(func(tx core.App) error {
		if err := tx.Save(user); err != nil {
			return err
		}

		if err := deleteInvites(tx, old); err != nil {
			return err
		}

		return deleteInvites(tx, email)
	})
	if err != nil {
		data["Error"] = err.Error()
		return renderAccount(e, data)
	}

	if err := setSession(e, user); err != nil {
		return err
	}

	data["Saved"] = true

	return renderAccount(e, data)
}
