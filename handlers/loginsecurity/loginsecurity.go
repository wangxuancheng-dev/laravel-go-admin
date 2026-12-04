package loginsecurity

import (
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/loginsec"
	"app/internal/logretention"
	"app/internal/tenancy"
	"app/models"
	"app/modules/settings"
)

type PolicyForm struct {
	MinPasswordLength int `json:"min_password_length"`
	LockoutAttempts   int `json:"lockout_attempts"`
	LockoutMinutes    int `json:"lockout_minutes"`
	OperationDays     int `json:"operation_days"`
	SecurityDays      int `json:"security_days"`
}

func (f *PolicyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.MinPasswordLength, rule.Required, rule.Min(6), rule.Max(128)),
		rule.Field(&f.LockoutAttempts, rule.Required, rule.Min(1), rule.Max(100)),
		rule.Field(&f.LockoutMinutes, rule.Required, rule.Min(1), rule.Max(60)),
		rule.Field(&f.OperationDays, rule.Required, rule.Min(7), rule.Max(3650)),
		rule.Field(&f.SecurityDays, rule.Required, rule.Min(30), rule.Max(3650)),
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
	retention := logretention.Load(r)
	entries, err := model.Query[models.IPAllowlistEntry]().OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/security/Login", inertia.Props{
		"policy": map[string]int{
			"min_password_length": policy.MinPasswordLength,
			"lockout_attempts":    policy.LockoutAttempts,
			"lockout_minutes":     policy.LockoutMinutes,
			"operation_days":      retention.OperationDays,
			"security_days":       retention.SecurityDays,
		},
		"entries": entries,
	})
}

func UpdatePolicy(r *web.Request) *web.Response {
	form, err := r.Validate[PolicyForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := settings.PutMany(r, map[string]string{
		loginsec.KeyMinPasswordLen:    strconv.Itoa(form.MinPasswordLength),
		loginsec.KeyLockoutAttempts:   strconv.Itoa(form.LockoutAttempts),
		loginsec.KeyLockoutMinutes:    strconv.Itoa(form.LockoutMinutes),
		logretention.KeyOperationDays: strconv.Itoa(form.OperationDays),
		logretention.KeySecurityDays:  strconv.Itoa(form.SecurityDays),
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
