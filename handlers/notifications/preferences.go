package notifications

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/tenancy"
	"app/models"
)

func Preferences(r *web.Request) *web.Response {
	user := authz.User(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	rows, err := actions.ListPreferences(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/notifications/Preferences", inertia.Props{
		"preferences": rows,
		"events":      models.NotificationEvents(),
	})
}

type PrefForm struct {
	Event string `json:"event"`
	Mail  bool   `json:"mail"`
	InApp bool   `json:"in_app"`
}

func (f *PrefForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Event, rule.Required, rule.In(
			models.NotifyUserCreated,
			models.NotifyExportReady,
			models.NotifyWebhookFailed,
			models.NotifySecurity,
		)),
	)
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
	r.Session().Flash("status", "Notification preferences saved.")
	return web.Redirect(tenancy.Path(r, "/notifications/preferences"))
}
