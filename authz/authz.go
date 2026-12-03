// Package authz loads the signed-in user's roles and permissions once per
// request and checks permission slugs against them.
package authz

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
)

type contextKey struct{}
type scopesKey struct{}

// LoadUser runs in the web group after the session guard, before Inertia shares props.
type LoadUser struct{}

func (LoadUser) Handle(r *web.Request, next web.Next) *web.Response {
	current := models.CurrentUser(r)
	if current == nil {
		return next(r)
	}

	user, err := model.Query[models.User]().With("roles.permissions").Find(r, current.ID)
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

// WithScopes restricts Can checks to the listed permission slugs (or "*" for none).
func WithScopes(ctx context.Context, scopes string) context.Context {
	parts := parseScopes(scopes)
	if len(parts) == 0 {
		return ctx
	}
	return context.WithValue(ctx, scopesKey{}, parts)
}

func Scopes(ctx context.Context) []string {
	scopes, _ := ctx.Value(scopesKey{}).([]string)
	return scopes
}

func Can(ctx context.Context, slug string) bool {
	user := User(ctx)
	if user == nil || !user.HasPermission(slug) {
		return false
	}
	scopes := Scopes(ctx)
	if len(scopes) == 0 || slices.Contains(scopes, "*") {
		return true
	}
	return slices.Contains(scopes, slug)
}

// Permission forbids users who lack Slug.
type Permission struct {
	Slug string
}

func (m Permission) Handle(r *web.Request, next web.Next) *web.Response {
	if User(r) == nil {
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
