package sms

import (
	"context"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/notification"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/module"
	"app/modules/settings"
	"app/notifications"
	"app/oplog"
	smsplugin "plugins/sms"
)

// KeyAlertPhone is the number team alerts are texted to; empty turns them off.
const KeyAlertPhone = "sms_alert_phone"

// AlertForm is the workspace's alert number. The gateway, its signature and
// templates are the platform's, in env; the workspace only chooses who is
// texted.
type AlertForm struct {
	Phone string `json:"phone"`
}

func (f *AlertForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Phone, rule.Max(30), rule.Func(validPhone)))
}

func alertsEnabled(ctx context.Context) bool {
	p := smsplugin.From(ctx)
	return p.Enabled() && p.Config().AlertTemplate != ""
}

func loadRoutes(ctx context.Context) (module.GroupRoutes, error) {
	if !alertsEnabled(ctx) {
		return module.GroupRoutes{}, nil
	}
	phone, err := settings.Get(ctx, KeyAlertPhone, "")
	if err != nil || phone == "" {
		return module.GroupRoutes{}, err
	}

	return module.GroupRoutes{Default: smsplugin.Route{Phone: phone}}, nil
}

func UpdateAlerts(r *web.Request) *web.Response {
	form, err := r.Validate[AlertForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := settings.Get(r, KeyAlertPhone, "")
	if err != nil {
		return web.Fail(err)
	}
	phone := ""
	if form.Phone != "" {
		phone = normalized(r, form.Phone)
	}
	if err := settings.PutMany(r, map[string]string{KeyAlertPhone: phone}); err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, map[string]any{KeyAlertPhone: before}, map[string]any{KeyAlertPhone: phone})
	inertia.Flash(r, "status", "SMS alert number saved.")

	return web.RedirectRoute("settings.edit")
}

// StoreAlertTest texts a test alert to the saved number, so a number the
// gateway refuses shows up now rather than when an alert is lost.
func StoreAlertTest(r *web.Request) *web.Response {
	routes, err := loadRoutes(r)
	if err != nil {
		return web.Fail(err)
	}
	if routes.Default == nil {
		inertia.Flash(r, "error", "Save an SMS alert number first.")
		return web.RedirectRoute("settings.edit")
	}
	site, _ := settings.Get(r, settings.KeySiteName, "")
	notice := notifications.GroupNotice{Message: smsplugin.Alert("Test message", site)}
	if err := notification.Send(r, notice, notification.Routes{smsplugin.ChannelName: routes.Default}); err != nil {
		inertia.Flash(r, "error", "The gateway refused the text message: "+err.Error())
		return web.RedirectRoute("settings.edit")
	}
	inertia.Flash(r, "status", "Test message sent.")

	return web.RedirectRoute("settings.edit")
}

// alertChannel texts team alerts to the workspace's number, and platform
// alerts to the operators': SMS_ALERT_PHONE, or the number SMS_ALERT_PHONES
// gives the alert's type ("plan.ending=13800138000,...").
var alertChannel = module.GroupChannel{
	Channel:   smsplugin.ChannelName,
	Workspace: loadRoutes,
	Operators: func(env *config.Env) module.GroupRoutes {
		cfg, err := smsplugin.ConfigFromEnv(env)
		if err != nil || !cfg.Enabled() || cfg.AlertTemplate == "" {
			return module.GroupRoutes{}
		}
		routes := module.GroupRoutes{ByAlert: map[string]any{}}
		if phone := env.String("SMS_ALERT_PHONE", ""); phone != "" {
			routes.Default = smsplugin.Route{Phone: phone}
		}
		for alert, phone := range module.ParseAlertMap(env.String("SMS_ALERT_PHONES", "")) {
			routes.ByAlert[alert] = smsplugin.Route{Phone: phone}
		}

		return routes
	},
	Message: func(title, body string) any { return smsplugin.Alert(title, body) },
}

// alertSection is the number form on Settings.
var alertSection = module.Section{
	Page: "settings",
	Props: func(r *web.Request) (any, error) {
		if !alertsEnabled(r) {
			return nil, nil
		}
		phone, err := settings.Get(r, KeyAlertPhone, "")
		if err != nil {
			return nil, err
		}

		return map[string]any{"alerts": map[string]any{"phone": phone}}, nil
	},
}
