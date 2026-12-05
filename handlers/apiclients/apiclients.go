package apiclients

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/apiscope"
	"app/internal/tenancy"
	"app/models"
)

type Issue struct {
	Name    string `json:"name"`
	Scopes  string `json:"scopes"`
	Service bool   `json:"service"`
}

func (f *Issue) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Scopes, rule.Max(255), rule.Func(knownScopes)),
	)
}

func knownScopes(_ context.Context, field validation.Field) error {
	if !apiscope.Valid(field.String()) {
		return field.Fail("Use scopes from the list, or *.")
	}
	return nil
}

func Index(r *web.Request) *web.Response {
	if res := denyScopedClient(r); res != nil {
		return res
	}
	clients, err := actions.ListAPIClients(r)
	if err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{"data": clients, "scopes": apiscope.All()})
	}
	return inertia.Render("admin/api-clients/Index", inertia.Props{
		"clients": clients,
		"plain":   r.Session().Get("api_client_key"),
		"scopes":  apiscope.All(),
	})
}

func Store(r *web.Request) *web.Response {
	if res := denyScopedClient(r); res != nil {
		return res
	}
	form, err := r.Validate[Issue]()
	if err != nil {
		return web.Fail(err)
	}
	actor := authz.User(r)
	if actor == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	var userID *int64
	if form.Service {
		if !mayGrant(actor, form.Scopes) {
			return web.Invalid("scopes", "A service key can only carry permissions you hold; an unrestricted one needs an administrator.")
		}
	} else {
		userID = &actor.ID
	}
	plain, client, err := actions.IssueAPIClient(r, userID, form.Name, form.Scopes)
	if err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.Created(map[string]any{
			"key":        plain,
			"id":         client.ID,
			"name":       client.Name,
			"scopes":     client.Scopes,
			"service":    client.IsService(),
			"created_at": client.CreatedAt,
		})
	}
	r.Session().Flash("api_client_key", plain)
	inertia.Flash(r, "status", "API client key created. Copy it now; it is shown once.")
	return web.Redirect(tenancy.Path(r, "/api-clients"))
}

func Destroy(r *web.Request) *web.Response {
	if res := denyScopedClient(r); res != nil {
		return res
	}
	id, err := r.PathInt("client")
	if err != nil {
		return web.Fail(auth.Deny("Client not found."))
	}
	if err := actions.RevokeAPIClient(r, id); err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.NoContent()
	}
	inertia.Flash(r, "status", "API client revoked.")
	return web.Redirect(tenancy.Path(r, "/api-clients"))
}

func Rotate(r *web.Request) *web.Response {
	if res := denyScopedClient(r); res != nil {
		return res
	}
	id, err := r.PathInt("client")
	if err != nil {
		return web.Fail(auth.Deny("Client not found."))
	}
	existing, err := model.Query[models.APIClient]().Find(r, id)
	if err != nil {
		return web.Fail(err)
	}
	if !mayRotate(authz.User(r), existing) {
		return web.Fail(auth.Deny("You can only rotate your own keys or service keys whose permissions you hold."))
	}
	plain, client, err := actions.RotateAPIClientKey(r, id)
	if err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{"id": client.ID, "key": plain})
	}
	r.Session().Flash("api_client_key", plain)
	inertia.Flash(r, "status", "API client key rotated. Copy it now; it is shown once.")
	return web.Redirect(tenancy.Path(r, "/api-clients"))
}

func denyScopedClient(r *web.Request) *web.Response {
	if authz.IsService(r) {
		return web.Fail(auth.Deny("API client keys cannot manage API clients."))
	}
	scopes := authz.Scopes(r)
	if len(scopes) == 0 || (len(scopes) == 1 && scopes[0] == "*") {
		return nil
	}
	return web.Fail(auth.Deny("API client keys cannot manage API clients."))
}

// mayGrant reports whether actor may issue a service key with scopes. A service
// key acts without a user, so the actor must hold everything it grants.
func mayGrant(actor *models.User, scopes string) bool {
	if actor.IsAdmin() {
		return true
	}
	parts := strings.Split(apiscope.Normalize(scopes), ",")
	if slices.Contains(parts, "*") {
		return false
	}
	for _, permission := range apiscope.Permissions(parts) {
		if !actor.HasPermission(permission) {
			return false
		}
	}
	return true
}

// mayRotate reports whether actor may take a fresh key for client: rotating
// hands over the key, so it's limited to the actor's own keys and service keys
// they could have issued.
func mayRotate(actor *models.User, client models.APIClient) bool {
	if actor == nil {
		return false
	}
	if client.UserID == nil {
		return mayGrant(actor, client.Scopes)
	}
	return *client.UserID == actor.ID || actor.IsAdmin()
}
