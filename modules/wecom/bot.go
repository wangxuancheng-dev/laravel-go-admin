package wecom

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/notification"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/settings"
	"app/notifications"
	"app/oplog"
	wecomplugin "plugins/wecom"
)

// KeyBotWebhook is the default group's webhook; KeyBotWebhook + "." + an
// alert type is that alert's own group.
const KeyBotWebhook = "wecom_bot_webhook"

func webhookKey(alert string) string {
	if alert == "" {
		return KeyBotWebhook
	}
	return KeyBotWebhook + "." + alert
}

// Bot is the workspace's WeCom groups: team alerts such as a plan ending are
// posted to the group set for their type, else to the default group, as well
// as to each user.
type Bot struct {
	Webhook string     `json:"webhook"`
	Alerts  []AlertBot `json:"alerts"`
}

// AlertBot is the group for one alert type; an empty webhook uses the
// default group.
type AlertBot struct {
	Alert   string `json:"alert"`
	Webhook string `json:"webhook"`
}

func loadBot(ctx context.Context, scope module.Scope) (Bot, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Bot{}, err
	}
	bot := Bot{Webhook: values[KeyBotWebhook], Alerts: []AlertBot{}}
	for _, alert := range module.GroupAlerts(scope) {
		bot.Alerts = append(bot.Alerts, AlertBot{Alert: alert, Webhook: values[webhookKey(alert)]})
	}
	return bot, nil
}

// loadRoutes returns where posts go for each alert in scope.
func loadRoutes(ctx context.Context, scope module.Scope) (module.GroupRoutes, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return module.GroupRoutes{}, err
	}
	routes := module.GroupRoutes{ByAlert: map[string]any{}}
	if webhook := values[KeyBotWebhook]; webhook != "" {
		routes.Default = wecomplugin.BotRoute{Webhook: webhook}
	}
	for _, alert := range module.GroupAlerts(scope) {
		if webhook := values[webhookKey(alert)]; webhook != "" {
			routes.ByAlert[alert] = wecomplugin.BotRoute{Webhook: webhook}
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

// BotForm is the groups' webhooks; an empty one clears its group.
type BotForm struct {
	Webhook string         `json:"webhook"`
	Alerts  []AlertBotForm `json:"alerts"`
}

func (f *BotForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Webhook, rule.Max(300), rule.Func(validWebhook)),
		rule.Field(&f.Alerts, rule.Max(50)),
	)
}

type AlertBotForm struct {
	Alert   string `json:"alert"`
	Webhook string `json:"webhook"`
}

func (a *AlertBotForm) Rules() validation.Rules {
	return validation.For(a,
		rule.Field(&a.Alert, rule.Required, rule.Max(100)),
		rule.Field(&a.Webhook, rule.Max(300), rule.Func(validWebhook)),
	)
}

func validWebhook(_ context.Context, field validation.Field) error {
	if value := field.String(); value != "" && !wecomplugin.ValidWebhook(value) {
		return field.Fail("Use the webhook URL of a WeCom group bot.")
	}
	return nil
}

func saveBot(ctx context.Context, form *BotForm, scope module.Scope) error {
	values := map[string]string{KeyBotWebhook: form.Webhook}
	known := module.GroupAlerts(scope)
	for _, alert := range known {
		values[webhookKey(alert)] = ""
	}
	for _, a := range form.Alerts {
		if !slices.Contains(known, a.Alert) {
			continue
		}
		values[webhookKey(a.Alert)] = a.Webhook
	}
	return settings.PutMany(ctx, values)
}

func UpdateBot(r *web.Request) *web.Response {
	form, err := r.Validate[BotForm]()
	if err != nil {
		return web.Fail(err)
	}
	scope := tenancy.ScopeOf(r)
	before, err := loadBot(r, scope)
	if err != nil {
		return web.Fail(err)
	}
	if err := saveBot(r, &form, scope); err != nil {
		return web.Fail(err)
	}
	after, err := loadBot(r, scope)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, botChanges(before), botChanges(after))
	inertia.Flash(r, "status", "WeCom group saved.")
	return redirectSettings(r)
}

// StoreBotTest posts a test message to every saved group, so a wrong webhook
// shows up now rather than when an alert is lost.
func StoreBotTest(r *web.Request) *web.Response {
	routes, err := loadRoutes(r, tenancy.ScopeOf(r))
	if err != nil {
		return web.Fail(err)
	}
	groups := routes.All()
	if len(groups) == 0 {
		inertia.Flash(r, "error", "Save a WeCom group webhook first.")
		return redirectSettings(r)
	}
	site, _ := settings.Get(r, settings.KeySiteName, "")
	notice := notifications.GroupNotice{Message: botMessage("Test message", strings.TrimSpace(site+" can post to this group."))}
	for _, route := range groups {
		if err := notification.Send(r, notice, notification.Routes{wecomplugin.BotChannelName: route}); err != nil {
			inertia.Flash(r, "error", "WeCom refused the message: "+err.Error())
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

func botChanges(bot Bot) map[string]any {
	changes := map[string]any{KeyBotWebhook: bot.Webhook}
	for _, a := range bot.Alerts {
		changes[webhookKey(a.Alert)] = a.Webhook
	}
	return changes
}

// botChannel posts team alerts to the workspace's groups, and platform
// alerts to the operators' groups from platform Settings.
var botChannel = module.GroupChannel{
	Channel:   wecomplugin.BotChannelName,
	Workspace: workspaceRoutes,
	Operators: operatorRoutes,
	Message:   func(title, body string) any { return botMessage(title, body) },
}

func botMessage(title, body string) wecomplugin.BotMessage {
	return wecomplugin.BotMessage{Title: title, Text: body}
}

func botSectionFor(scope module.Scope) module.Section {
	return module.Section{
		Page: "settings",
		Props: func(r *web.Request) (any, error) {
			bot, err := loadBot(r, scope)
			if err != nil {
				return nil, err
			}
			if !authz.Can(r, "settings.manage") {
				bot.Webhook = masked(bot.Webhook)
				for i := range bot.Alerts {
					bot.Alerts[i].Webhook = masked(bot.Alerts[i].Webhook)
				}
			}
			return map[string]any{"bot": bot}, nil
		},
	}
}

var botSection = botSectionFor(module.Tenant)
var platformBotSection = botSectionFor(module.Platform)

func masked(webhook string) string {
	if webhook == "" {
		return ""
	}
	return "********"
}
