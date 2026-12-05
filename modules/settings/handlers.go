package settings

import (
	"context"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/oplog"
)

type Form struct {
	SiteName        string `json:"site_name"`
	SupportEmail    string `json:"support_email" transform:"lowercase"`
	DefaultTimezone string `json:"default_timezone"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SiteName, rule.Required, rule.Max(100)),
		rule.Field(&f.SupportEmail, rule.Email, rule.Max(150)),
		rule.Field(&f.DefaultTimezone, rule.Required, rule.In("UTC", "Asia/Shanghai")),
	)
}

func (f *Form) normalize() *web.Response {
	f.SiteName = strings.TrimSpace(f.SiteName)
	if f.SiteName == "" {
		return web.Invalid("site_name", "The site name field is required.")
	}
	return nil
}

func (f *Form) values() map[string]string {
	return map[string]string{
		KeySiteName:     f.SiteName,
		KeySupportEmail: f.SupportEmail,
		KeyDefaultTz:    f.DefaultTimezone,
	}
}

// save is shared by the web and API handlers; it returns the values it replaced.
func save(ctx context.Context, form *Form) (map[string]string, error) {
	before, _ := Map(ctx)
	return before, PutMany(ctx, form.values())
}

func anyValues(values map[string]string) map[string]any {
	out := make(map[string]any, len(values))
	for k, v := range values {
		out[k] = v
	}
	return out
}

func Edit(r *web.Request) *web.Response {
	values, err := Map(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/settings/Edit", inertia.Props{"settings": values})
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	if resp := form.normalize(); resp != nil {
		return resp
	}
	before, err := save(r, &form)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, anyValues(before), anyValues(form.values()))
	inertia.Flash(r, "status", "Settings saved.")
	return web.RedirectRoute("settings.edit")
}

func APIShow(r *web.Request) *web.Response {
	values, err := Map(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(values)
}

func APIUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	if resp := form.normalize(); resp != nil {
		return resp
	}
	if _, err := save(r, &form); err != nil {
		return web.Fail(err)
	}
	return web.JSON(form.values())
}
