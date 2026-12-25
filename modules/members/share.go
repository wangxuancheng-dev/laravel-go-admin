package members

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/module"
	"app/internal/tenancy"
)

// shareProps tells public pages who is signed in, and whether this
// workspace has member accounts at all, so the site header can leave out
// sign-in links where there is nowhere to sign in.
func shareProps(r *web.Request) (inertia.Props, error) {
	auth := map[string]any{
		"enabled": tenancy.ScopeOf(r) == module.Tenant && features.Enabled(r, Feature),
		"member":  nil,
	}
	if m := Current(r); m != nil {
		auth["member"] = map[string]any{"id": m.ID, "name": m.Name, "email": m.Email}
	}
	return inertia.Props{"member_auth": auth}, nil
}
