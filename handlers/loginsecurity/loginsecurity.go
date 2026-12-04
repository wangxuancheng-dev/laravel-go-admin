package loginsecurity

import (
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/loginsec"
	"app/internal/tenancy"
	"app/models"
	"app/modules/settings"
)

type PolicyForm struct {
	MinPasswordLength int `json:"min_password_length"`
	LockoutAttempts   int `json:"lockout_attempts"`
	LockoutMinutes    int `json:"lockout_minutes"`
}

func (f *PolicyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.MinPasswordLength, rule.Required, rule.Min(6), rule.Max(128)),
		rule.Field(&f.LockoutAttempts, rule.Required, rule.Min(1), rule.Max(100)),
		rule.Field(&f.LockoutMinutes, rule.Required, rule.Min(1), rule.Max(60)),
	)
}

type AllowForm struct {
	CIDR string `json:"cidr"`
	Note string `json:"note"`
}

func (f *AllowForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CIDR, rule.Required, rule.Max(64)),
		rule.Field(&f.Note, rule.Max(200)),
	)
}

func Edit(r *web.Request) *web.Response {
	policy := loginsec.Load(r)
	entries, err := model.Query[models.IPAllowlistEntry]().OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/security/Login", inertia.Props{
		"policy":  policy,
		"entries": entries,
	})
}

func UpdatePolicy(r *web.Request) *web.Response {
	form, err := r.Validate[PolicyForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := settings.PutMany(r, map[string]string{
		loginsec.KeyMinPasswordLen:  strconv.Itoa(form.MinPasswordLength),
		loginsec.KeyLockoutAttempts: strconv.Itoa(form.LockoutAttempts),
		loginsec.KeyLockoutMinutes:  strconv.Itoa(form.LockoutMinutes),
	}); err != nil {
		return web.Fail(err)
	}
	r.Session().Flash("status", "Login security policy saved.")
	return web.Redirect(tenancy.Path(r, "/login-security"))
}

func StoreAllow(r *web.Request) *web.Response {
	form, err := r.Validate[AllowForm]()
	if err != nil {
		return web.Fail(err)
	}
	entry := models.IPAllowlistEntry{CIDR: form.CIDR}
	if form.Note != "" {
		entry.Note = &form.Note
	}
	if err := model.Create(r, &entry); err != nil {
		return web.Fail(err)
	}
	return web.Redirect(tenancy.Path(r, "/login-security"))
}

func DestroyAllow(r *web.Request) *web.Response {
	entry, err := model.FromRoute[models.IPAllowlistEntry](r, "entry")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &entry); err != nil {
		return web.Fail(err)
	}
	return web.Redirect(tenancy.Path(r, "/login-security"))
}
