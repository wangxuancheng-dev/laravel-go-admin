package apiclients

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/apiscope"
	"app/internal/tenancy"
)

type Issue struct {
	Name    string `json:"name"`
	Scopes  string `json:"scopes"`
	Service bool   `json:"service"`
}

func (f *Issue) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Scopes, rule.Max(255)),
	)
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
	var userID *int64
	if !form.Service {
		user := authz.User(r)
		if user == nil || authz.IsService(r) {
			return web.Fail(auth.ErrUnauthenticated)
		}
		id := user.ID
		userID = &id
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
	r.Session().Flash("status", "API client key created. Copy it now; it is shown once.")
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
	r.Session().Flash("status", "API client revoked.")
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
	plain, client, err := actions.RotateAPIClientKey(r, id)
	if err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{"id": client.ID, "key": plain})
	}
	r.Session().Flash("api_client_key", plain)
	r.Session().Flash("status", "API client key rotated. Copy it now; it is shown once.")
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
