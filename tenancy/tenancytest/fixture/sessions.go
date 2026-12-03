package fixture

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/models"
	"app/tenancy"
)

type Credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// storeSession signs in an end user on a tenant host, or a staff identity on a platform host.
// The users provider finds by email only, so the flow checks the kind it expects (ADR-0007 C5).
func storeSession(r *web.Request) *web.Response {
	credentials, err := r.Bind[Credentials]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := auth.Validate[models.User](r, credentials.Email, credentials.Password)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil || user.Kind != expectedKind(r) {
		return web.Invalid("email", "These credentials do not match our records.")
	}

	if err := auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}
	if err := tenancy.MarkRealm(r); err != nil {
		return web.Fail(err)
	}

	return web.JSON(user)
}

// showCurrentUser answers the signed-in user and the database the request runs on, or 404 to a
// guest (C-11).
func showCurrentUser(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusNotFound)
	}
	database, err := db.SelectOne[string](r, "select current_database()")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"id": user.ID, "name": user.Name, "kind": user.Kind, "database": database})
}

func expectedKind(r *web.Request) models.UserKind {
	if _, ok := tenancy.FromContext(r); ok {
		return models.EndUser
	}

	return models.Staff
}
