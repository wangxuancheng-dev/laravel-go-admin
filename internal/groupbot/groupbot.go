// Package groupbot shares Settings storage for webhook-style group alert
// channels (Feishu / DingTalk / WeCom): default group + per-alert overrides,
// encrypted secrets, and route loading for module.GroupChannel.
package groupbot

import (
	"context"
	"slices"

	"go.laravel.com/crypt"

	"app/internal/module"
	"app/modules/settings"
)

// Keys are the settings key prefixes for one channel (e.g. feishu_bot_webhook).
type Keys struct {
	Webhook string
	Secret  string
}

func (k Keys) webhook(alert string) string { return suffixed(k.Webhook, alert) }
func (k Keys) secret(alert string) string  { return suffixed(k.Secret, alert) }

func suffixed(key, alert string) string {
	if alert == "" {
		return key
	}
	return key + "." + alert
}

// Bot is the workspace's groups as Settings pages show them.
type Bot struct {
	Webhook   string     `json:"webhook"`
	HasSecret bool       `json:"has_secret"`
	Alerts    []AlertBot `json:"alerts"`
}

// AlertBot is the group for one alert type; an empty webhook uses the default.
type AlertBot struct {
	Alert     string `json:"alert"`
	Webhook   string `json:"webhook"`
	HasSecret bool   `json:"has_secret"`
}

// Load reads the bot settings for scope.
func Load(ctx context.Context, scope module.Scope, keys Keys) (Bot, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Bot{}, err
	}
	bot := Bot{Webhook: values[keys.Webhook], HasSecret: values[keys.Secret] != "", Alerts: []AlertBot{}}
	for _, alert := range module.GroupAlerts(scope) {
		bot.Alerts = append(bot.Alerts, AlertBot{
			Alert:     alert,
			Webhook:   values[keys.webhook(alert)],
			HasSecret: values[keys.secret(alert)] != "",
		})
	}
	return bot, nil
}

// Route builds a channel-specific route from a webhook and plaintext secret.
type Route func(webhook, secret string) any

// LoadRoutes returns where posts go for each alert in scope.
func LoadRoutes(ctx context.Context, scope module.Scope, keys Keys, route Route) (module.GroupRoutes, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return module.GroupRoutes{}, err
	}
	routes := module.GroupRoutes{ByAlert: map[string]any{}}
	if routes.Default, err = savedRoute(ctx, values, keys, "", route); err != nil {
		return module.GroupRoutes{}, err
	}
	for _, alert := range module.GroupAlerts(scope) {
		r, err := savedRoute(ctx, values, keys, alert, route)
		if err != nil {
			return module.GroupRoutes{}, err
		}
		if r != nil {
			routes.ByAlert[alert] = r
		}
	}
	return routes, nil
}

func savedRoute(ctx context.Context, values map[string]string, keys Keys, alert string, route Route) (any, error) {
	webhook := values[keys.webhook(alert)]
	if webhook == "" {
		return nil, nil
	}
	secret := ""
	if sealed := values[keys.secret(alert)]; sealed != "" {
		var err error
		secret, err = crypt.DecryptString(ctx, sealed)
		if err != nil {
			return nil, err
		}
	}
	return route(webhook, secret), nil
}

// AlertInput is one alert row from a Settings form.
type AlertInput struct {
	Alert   string
	Webhook string
	Secret  string
}

// SaveInput is the default group plus per-alert overrides from a Settings form.
type SaveInput struct {
	Webhook     string
	Secret      string
	ClearSecret bool
	Alerts      []AlertInput
}

// Save writes bot settings for scope. Unknown alert types are ignored; missing
// known alerts clear their overrides.
func Save(ctx context.Context, scope module.Scope, keys Keys, in SaveInput) error {
	values := map[string]string{}
	if err := putGroup(ctx, values, keys, "", in.Webhook, in.Secret, in.ClearSecret); err != nil {
		return err
	}
	known := module.GroupAlerts(scope)
	for _, alert := range known {
		values[keys.webhook(alert)], values[keys.secret(alert)] = "", ""
	}
	for _, a := range in.Alerts {
		if !slices.Contains(known, a.Alert) {
			continue
		}
		delete(values, keys.secret(a.Alert))
		if err := putGroup(ctx, values, keys, a.Alert, a.Webhook, a.Secret, false); err != nil {
			return err
		}
	}
	return settings.PutMany(ctx, values)
}

func putGroup(ctx context.Context, values map[string]string, keys Keys, alert, webhook, secret string, clearSecret bool) error {
	values[keys.webhook(alert)] = webhook
	switch {
	case webhook == "" || clearSecret:
		values[keys.secret(alert)] = ""
	case secret != "":
		sealed, err := crypt.EncryptString(ctx, secret)
		if err != nil {
			return err
		}
		values[keys.secret(alert)] = sealed
	}
	return nil
}

// Changes maps a Bot to oplog-friendly keys (webhook + signed flags).
// signedKey is the root for HasSecret flags (e.g. "feishu_bot_signed").
func Changes(bot Bot, keys Keys, signedKey string) map[string]any {
	changes := map[string]any{keys.Webhook: bot.Webhook, signedKey: bot.HasSecret}
	for _, a := range bot.Alerts {
		changes[keys.webhook(a.Alert)] = a.Webhook
		changes[signedKey+"."+a.Alert] = a.HasSecret
	}
	return changes
}

// MaskWebhook hides a webhook for viewers without settings.manage.
func MaskWebhook(webhook string) string {
	if webhook == "" {
		return ""
	}
	return "********"
}
