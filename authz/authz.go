// Package authz loads the signed-in user's roles and permissions once per
// request and checks permission slugs against them.
package authz

import (
	"context"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/apiscope"
	"app/internal/module"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
)

type contextKey struct{}
type scopesKey struct{}
type serviceKey struct{}
type credentialKey struct{}

// LoadUser runs in the web group after the session guard, before Inertia shares props.
type LoadUser struct{}

func (LoadUser) Handle(r *web.Request, next web.Next) *web.Response {
	if IsService(r) {
		return next(r)
	}
	current := models.CurrentUser(r)
	if current == nil {
		return next(r)
	}
	if current.ID == 0 {
		return next(r.WithContext(context.WithValue(r.Context(), contextKey{}, current)))
	}

	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).With("roles.permissions", "department").Find(r, current.ID)
	if err != nil {
		return web.Fail(err)
	}

	return next(r.WithContext(context.WithValue(r.Context(), contextKey{}, &user)))
}

// User returns the signed-in user with roles and permissions, or nil for guests.
func User(ctx context.Context) *models.User {
	user, _ := ctx.Value(contextKey{}).(*models.User)
	return user
}

// WithScopes restricts Can checks to the listed API scopes (or "*").
func WithScopes(ctx context.Context, scopes string) context.Context {
	parts := parseScopes(scopes)
	if len(parts) == 0 {
		return ctx
	}
	return context.WithValue(ctx, scopesKey{}, parts)
}

// WithService marks the request as a tenant service account (no human user).
func WithService(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, serviceKey{}, name)
}

// WithCredential records which token or API client key authenticated the
// request, such as "token:12" or "client:3".
func WithCredential(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, credentialKey{}, id)
}

// Credential is the id WithCredential recorded, or "".
func Credential(ctx context.Context) string {
	id, _ := ctx.Value(credentialKey{}).(string)
	return id
}

func IsService(ctx context.Context) bool {
	_, ok := ctx.Value(serviceKey{}).(string)
	return ok
}

func ServiceName(ctx context.Context) string {
	name, _ := ctx.Value(serviceKey{}).(string)
	return name
}

func Scopes(ctx context.Context) []string {
	scopes, _ := ctx.Value(scopesKey{}).([]string)
	return scopes
}

func Can(ctx context.Context, slug string) bool {
	scopes := Scopes(ctx)
	if len(scopes) > 0 && !apiscope.Allows(scopes, slug) {
		return false
	}
	if IsService(ctx) {
		return len(scopes) > 0 && apiscope.Allows(scopes, slug)
	}
	user := User(ctx)
	return user != nil && user.HasPermission(slug)
}

// AuthorID is the human user id for user-owned creates. Service accounts have
// no user row, so creates that require a FK must use a user-linked client.
func AuthorID(ctx context.Context) (int64, error) {
	if IsService(ctx) {
		return 0, auth.Deny("Service accounts cannot create user-owned records. Issue a user-linked API client instead.")
	}
	user := User(ctx)
	if user == nil || user.ID == 0 {
		return 0, auth.ErrUnauthenticated
	}
	return user.ID, nil
}

// Owns reports whether the actor may change a record owned by ownerID,
// which is nil when its owner's account is gone: only a manager may change it.
// Service accounts skip ownership and rely on the route's permission middleware.
func Owns(ctx context.Context, ownerID *int64, manageSlug string) error {
	if IsService(ctx) {
		return nil
	}
	user := User(ctx)
	if user == nil {
		return auth.ErrUnauthenticated
	}
	if (ownerID == nil || *ownerID != user.ID) && !Can(ctx, manageSlug) {
		return auth.Deny("You can only change your own records.")
	}
	return nil
}

// Permission forbids users who lack Slug.
type Permission struct {
	Slug string
}

func (m Permission) Handle(r *web.Request, next web.Next) *web.Response {
	if !IsService(r) && User(r) == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	if IsService(r) && len(Scopes(r)) == 0 {
		return web.Fail(auth.ErrUnauthenticated)
	}
	if !Can(r, m.Slug) {
		return web.Fail(auth.Deny("You do not have permission to perform this action."))
	}
	return next(r)
}

// HomeRoute names the landing page of the console serving the request.
func HomeRoute(ctx context.Context) string {
	if tenancy.ScopeOf(ctx) == module.Platform {
		return "platform.dashboard"
	}
	return "dashboard"
}

func parseScopes(scopes string) []string {
	var out []string
	for _, part := range strings.Split(scopes, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
