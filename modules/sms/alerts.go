package sms

import (
	"context"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/notification"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/settings"
	"app/notifications"
	"app/oplog"
	smsplugin "plugins/sms"
)

// KeyAlertPhone is the default number alerts are texted to; KeyAlertPhone +
// "." + an alert type is that alert's own number. Empty turns that route off.
const KeyAlertPhone = "sms_alert_phone"

func phoneKey(alert string) string {
	if alert == "" {
		return KeyAlertPhone
	}
	return KeyAlertPhone + "." + alert
}

// Alerts is who receives text alerts in this console: the default number,
// or a number of its own for each alert type.
type Alerts struct {
	Phone  string       `json:"phone"`
	Alerts []AlertPhone `json:"alerts"`
}

// AlertPhone is the number for one alert type; empty uses the default.
type AlertPhone struct {
	Alert string `json:"alert"`
	Phone string `json:"phone"`
}

func alertsEnabled(ctx context.Context) bool {
	cfg := smsplugin.From(ctx).ConfigFor(ctx)
	return cfg.Enabled() && cfg.AlertTemplate != ""
}

func loadAlerts(ctx context.Context, scope module.Scope) (Alerts, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Alerts{}, err
	}
	out := Alerts{Phone: values[KeyAlertPhone], Alerts: []AlertPhone{}}
	for _, alert := range module.GroupAlerts(scope) {
		out.Alerts = append(out.Alerts, AlertPhone{Alert: alert, Phone: values[phoneKey(alert)]})
	}
	return out, nil
}

func loadRoutes(ctx context.Context, scope module.Scope) (module.GroupRoutes, error) {
	if !alertsEnabled(ctx) {
		return module.GroupRoutes{}, nil
	}
	alerts, err := loadAlerts(ctx, scope)
	if err != nil {
		return module.GroupRoutes{}, err
	}
	routes := module.GroupRoutes{ByAlert: map[string]any{}}
	if alerts.Phone != "" {
		routes.Default = smsplugin.Route{Phone: alerts.Phone}
	}
	for _, a := range alerts.Alerts {
		if a.Phone != "" {
			routes.ByAlert[a.Alert] = smsplugin.Route{Phone: a.Phone}
		}
	}
	return routes, nil
}

func workspaceRoutes(ctx context.Context) (module.GroupRoutes, error) {
	return loadRoutes(ctx, module.Tenant)
}

func operatorRoutes(ctx context.Context) (module.GroupRoutes, error) {
	return loadRoutes(ctx, module.Platform)
}

// AlertForm is the alert numbers for this console.
type AlertForm struct {
	Phone  string           `json:"phone"`
	Alerts []AlertPhoneForm `json:"alerts"`
}

func (f *AlertForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Phone, rule.Max(30), rule.Func(validPhone)),
		rule.Field(&f.Alerts, rule.Max(50)),
	)
}

type AlertPhoneForm struct {
	Alert string `json:"alert"`
	Phone string `json:"phone"`
}

func (a *AlertPhoneForm) Rules() validation.Rules {
	return validation.For(a,
		rule.Field(&a.Alert, rule.Required, rule.Max(100)),
		rule.Field(&a.Phone, rule.Max(30), rule.Func(validPhone)),
	)
}

func saveAlerts(ctx context.Context, form *AlertForm, scope module.Scope) (Alerts, error) {
	phone := ""
	if form.Phone != "" {
		phone = normalized(ctx, form.Phone)
	}
	values := map[string]string{KeyAlertPhone: phone}
	known := module.GroupAlerts(scope)
	for _, alert := range known {
		values[phoneKey(alert)] = ""
	}
	for _, a := range form.Alerts {
		if !slices.Contains(known, a.Alert) {
			continue
		}
		if a.Phone == "" {
			continue
		}
		values[phoneKey(a.Alert)] = normalized(ctx, a.Phone)
	}
	if err := settings.PutMany(ctx, values); err != nil {
		return Alerts{}, err
	}
	return loadAlerts(ctx, scope)
}

func UpdateAlerts(r *web.Request) *web.Response {
	form, err := r.Validate[AlertForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope := tenancy.ScopeOf(r)
	before, err := loadAlerts(r, scope)
	if err != nil {
		return web.Fail(err)
	}
	after, err := saveAlerts(r, &form, scope)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, alertChanges(before), alertChanges(after))
	inertia.Flash(r, "status", "SMS alert number saved.")
	return redirectSettings(r)
}

// StoreAlertTest texts a test alert to every saved number, so a number the
// gateway refuses shows up now rather than when an alert is lost.
func StoreAlertTest(r *web.Request) *web.Response {
	routes, err := loadRoutes(r, tenancy.ScopeOf(r))
	if err != nil {
		return web.Fail(err)
	}
	phones := routes.All()
	if len(phones) == 0 {
		inertia.Flash(r, "error", "Save an SMS alert number first.")
		return redirectSettings(r)
	}
	site, _ := settings.Get(r, settings.KeySiteName, "")
	notice := notifications.GroupNotice{Message: smsplugin.Alert("Test message", site)}
	for _, route := range phones {
		if err := notification.Send(r, notice, notification.Routes{smsplugin.ChannelName: route}); err != nil {
			i18n.FlashText(r, "error", i18n.En("sms.gateway_refused", "detail", err.Error()))
			return redirectSettings(r)
		}
	}
	inertia.Flash(r, "status", "Test message sent.")
	return redirectSettings(r)
}

func redirectSettings(r *web.Request) *web.Response {
	if tenancy.ScopeOf(r) == module.Platform {
		return web.RedirectRoute("platform.settings.edit")
	}
	return web.RedirectRoute("settings.edit")
}

func alertChanges(alerts Alerts) map[string]any {
	changes := map[string]any{KeyAlertPhone: alerts.Phone}
	for _, a := range alerts.Alerts {
		changes[phoneKey(a.Alert)] = a.Phone
	}
	return changes
}

// alertChannel texts team alerts to the workspace's numbers, and platform
// alerts to the operators' numbers from platform Settings.
var alertChannel = module.GroupChannel{
	Channel:   smsplugin.ChannelName,
	Workspace: workspaceRoutes,
	Operators: operatorRoutes,
	Message:   func(title, body string) any { return smsplugin.Alert(title, body) },
}
