package notifications

import (
	"context"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/i18n"
	"app/internal/module"
	"app/internal/tenancy"
)

func Preferences(r *web.Request) *web.Response {
	user := authz.User(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	rows, err := actions.ListPreferences(r, user.ID, events(r))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/notifications/Preferences", inertia.Props{
		"preferences": rows,
		"events":      events(r),
	})
}

// events lists what the console's users can be notified of.
func events(ctx context.Context) []string {
	scope := tenancy.ScopeOf(ctx)
	if scope != module.Platform {
		scope = module.Tenant
	}
	return module.Notifications(scope)
}

type PrefForm struct {
	Event string `json:"event"`
	Mail  bool   `json:"mail"`
	InApp bool   `json:"in_app"`
}

func (f *PrefForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Event, rule.Required, rule.Func(func(ctx context.Context, field validation.Field) error {
		if !slices.Contains(events(ctx), field.String()) {
			return field.Fail("The selected :attribute is invalid.")
		}
		return nil
	})))
}

func UpdatePreferences(r *web.Request) *web.Response {
	user := authz.User(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	form, err := r.Validate[PrefForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.UpsertPreference(r, user.ID, form.Event, form.Mail, form.InApp); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "notifications.preferences_saved")
	return web.Redirect(tenancy.Path(r, "/notifications/preferences"))
}
