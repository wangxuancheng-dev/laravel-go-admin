package settings

import (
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
	before, _ := Map(r)
	if err := PutMany(r, map[string]string{
		KeySiteName:     form.SiteName,
		KeySupportEmail: form.SupportEmail,
		KeyDefaultTz:    form.DefaultTimezone,
	}); err != nil {
		return web.Fail(err)
	}
	after := map[string]any{
		KeySiteName: form.SiteName, KeySupportEmail: form.SupportEmail, KeyDefaultTz: form.DefaultTimezone,
	}
	beforeAny := map[string]any{}
	for k, v := range before {
		beforeAny[k] = v
	}
	oplog.SetChanges(r, beforeAny, after)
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
	if err := PutMany(r, map[string]string{
		KeySiteName:     form.SiteName,
		KeySupportEmail: form.SupportEmail,
		KeyDefaultTz:    form.DefaultTimezone,
	}); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{
		KeySiteName:     form.SiteName,
		KeySupportEmail: form.SupportEmail,
		KeyDefaultTz:    form.DefaultTimezone,
	})
}
