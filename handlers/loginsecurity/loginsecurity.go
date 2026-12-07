package loginsecurity

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/loginsec"
	"app/internal/logretention"
	"app/internal/oplogcfg"
	"app/internal/tenancy"
	"app/models"
	"app/modules/settings"
	"app/oplog"
)

type PolicyForm struct {
	MinPasswordLength int    `json:"min_password_length"`
	LockoutAttempts   int    `json:"lockout_attempts"`
	LockoutMinutes    int    `json:"lockout_minutes"`
	SessionMaxDays    int    `json:"session_max_days"`
	OperationDays     int    `json:"operation_days"`
	SecurityDays      int    `json:"security_days"`
	OplogRedactKeys   string `json:"oplog_redact_keys"`
}

func (f *PolicyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.MinPasswordLength, rule.Required, rule.Min(6), rule.Max(128)),
		rule.Field(&f.LockoutAttempts, rule.Required, rule.Min(1), rule.Max(100)),
		rule.Field(&f.LockoutMinutes, rule.Required, rule.Min(1), rule.Max(60)),
		rule.Field(&f.SessionMaxDays, rule.Required, rule.Min(1), rule.Max(loginsec.MaxSessionDays)),
		rule.Field(&f.OperationDays, rule.Required, rule.Min(logretention.MinOperationDays), rule.Func(withinPlan)),
		rule.Field(&f.SecurityDays, rule.Required, rule.Min(logretention.MinSecurityDays), rule.Func(withinPlan)),
		rule.Field(&f.OplogRedactKeys, rule.Max(500)),
	)
}

func withinPlan(ctx context.Context, field validation.Field) error {
	limit := logretention.MaxDays(ctx)
	if n, ok := field.Number(); ok && n > float64(limit) {
		return field.Fail("Your plan keeps logs for at most " + strconv.Itoa(limit) + " days.")
	}
	return nil
}

type AllowForm struct {
	CIDR string `json:"cidr"`
	Note string `json:"note"`
}

func (f *AllowForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CIDR, rule.Required, rule.Max(64), rule.Func(func(_ context.Context, field validation.Field) error {
			if !loginsec.ValidEntry(field.String()) {
				return field.Fail("Enter an IP address or a CIDR range such as 203.0.113.0/24.")
			}
			return nil
		})),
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
	props := inertia.Props{
		"policy": map[string]any{
			"min_password_length": policy.MinPasswordLength,
			"lockout_attempts":    policy.LockoutAttempts,
			"lockout_minutes":     policy.LockoutMinutes,
			"session_max_days":    policy.SessionMaxDays,
			"operation_days":      retention.OperationDays,
			"security_days":       retention.SecurityDays,
			"oplog_redact_keys":   oplogcfg.Stored(r),
		},
		"oplog_default_redact_keys": strings.Join(oplog.DefaultRedactKeys, ", "),
		"entries":                   entries,
		"allowlist_enabled":         features.Enabled(r, features.IPAllowlist),
		"max_log_days":              logretention.MaxDays(r),
		// A workspace signs in through its own Feishu app on plans with
		// single sign-on; the platform console uses FEISHU_*.
		"feishu_login_enabled": false,
	}
	if tenancy.OnTenantDatabase(r) && features.Enabled(r, features.SSO) {
		login, err := settings.LoadFeishuLogin(r)
		if err != nil {
			return web.Fail(err)
		}
		props["feishu_login"] = login
		props["feishu_login_enabled"] = true
		props["feishu_login_callbacks"] = settings.FeishuCallbacks(r)
	}
	return inertia.Render("admin/security/Login", props)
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
		loginsec.KeySessionMaxDays:    strconv.Itoa(form.SessionMaxDays),
		logretention.KeyOperationDays: strconv.Itoa(form.OperationDays),
		logretention.KeySecurityDays:  strconv.Itoa(form.SecurityDays),
		oplogcfg.KeyRedactKeys:        normalizeRedactKeys(form.OplogRedactKeys),
	}); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "status", "Login security policy saved.")
	return web.Redirect(tenancy.Path(r, "/login-security"))
}

func normalizeRedactKeys(raw string) string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := map[string]struct{}{}
	for _, part := range parts {
		key := strings.ToLower(strings.TrimSpace(part))
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	return strings.Join(out, ", ")
}

func StoreAllow(r *web.Request) *web.Response {
	if !features.Enabled(r, features.IPAllowlist) {
		return web.Abort(403)
	}
	form, err := r.Validate[AllowForm]()
	if err != nil {
		return web.Fail(err)
	}
	existing, err := allowlist(r, 0)
	if err != nil {
		return web.Fail(err)
	}
	if !loginsec.Covers(append(existing, form.CIDR), r.IP()) {
		return web.Invalid("cidr", "This would lock you out: allow your own address ("+r.IP()+") first.")
	}
	entry := models.IPAllowlistEntry{CIDR: strings.TrimSpace(form.CIDR)}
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
	remaining, err := allowlist(r, entry.ID)
	if err != nil {
		return web.Fail(err)
	}
	if len(remaining) > 0 && !loginsec.Covers(remaining, r.IP()) {
		return web.Invalid("cidr", "Removing this entry would lock you out ("+r.IP()+").")
	}
	if err := model.Delete(r, &entry); err != nil {
		return web.Fail(err)
	}
	return web.Redirect(tenancy.Path(r, "/login-security"))
}

// allowlist returns the allowlist's entries, leaving out the one with exceptID.
func allowlist(r *web.Request, exceptID int64) ([]string, error) {
	rows, err := model.Query[models.IPAllowlistEntry]().Where("id", "!=", exceptID).Get(r)
	if err != nil {
		return nil, err
	}
	entries := make([]string, len(rows))
	for i, row := range rows {
		entries[i] = row.CIDR
	}
	return entries, nil
}
