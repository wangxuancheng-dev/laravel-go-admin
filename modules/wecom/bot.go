package wecom

import (
	"context"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/notification"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/module"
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

func loadBot(ctx context.Context) (Bot, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Bot{}, err
	}
	bot := Bot{Webhook: values[KeyBotWebhook], Alerts: []AlertBot{}}
	for _, alert := range module.GroupAlerts(module.Tenant) {
		bot.Alerts = append(bot.Alerts, AlertBot{Alert: alert, Webhook: values[webhookKey(alert)]})
	}

	return bot, nil
}

// loadRoutes returns where the workspace posts each alert.
func loadRoutes(ctx context.Context) (module.GroupRoutes, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return module.GroupRoutes{}, err
	}
	routes := module.GroupRoutes{ByAlert: map[string]any{}}
	if webhook := values[KeyBotWebhook]; webhook != "" {
		routes.Default = wecomplugin.BotRoute{Webhook: webhook}
	}
	for _, alert := range module.GroupAlerts(module.Tenant) {
		if webhook := values[webhookKey(alert)]; webhook != "" {
			routes.ByAlert[alert] = wecomplugin.BotRoute{Webhook: webhook}
		}
	}

	return routes, nil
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
		rule.Field(&a.Alert, rule.Required, rule.In(module.GroupAlerts(module.Tenant)...)),
		rule.Field(&a.Webhook, rule.Max(300), rule.Func(validWebhook)),
	)
}

func validWebhook(_ context.Context, field validation.Field) error {
	if value := field.String(); value != "" && !wecomplugin.ValidWebhook(value) {
		return field.Fail("Use the webhook URL of a WeCom group bot.")
	}

	return nil
}

func saveBot(ctx context.Context, form *BotForm) error {
	values := map[string]string{KeyBotWebhook: form.Webhook}
	for _, alert := range module.GroupAlerts(module.Tenant) {
		values[webhookKey(alert)] = ""
	}
	for _, a := range form.Alerts {
		values[webhookKey(a.Alert)] = a.Webhook
	}

	return settings.PutMany(ctx, values)
}

func UpdateBot(r *web.Request) *web.Response {
	form, err := r.Validate[BotForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := loadBot(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := saveBot(r, &form); err != nil {
		return web.Fail(err)
	}
	after, err := loadBot(r)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, botChanges(before), botChanges(after))
	inertia.Flash(r, "status", "WeCom group saved.")

	return web.RedirectRoute("settings.edit")
}

// StoreBotTest posts a test message to every saved group, so a wrong webhook
// shows up now rather than when an alert is lost.
func StoreBotTest(r *web.Request) *web.Response {
	routes, err := loadRoutes(r)
	if err != nil {
		return web.Fail(err)
	}
	groups := routes.All()
	if len(groups) == 0 {
		inertia.Flash(r, "error", "Save a WeCom group webhook first.")
		return web.RedirectRoute("settings.edit")
	}
	site, _ := settings.Get(r, settings.KeySiteName, "")
	notice := notifications.GroupNotice{Message: botMessage("Test message", strings.TrimSpace(site+" can post to this group."))}
	for _, route := range groups {
		if err := notification.Send(r, notice, notification.Routes{wecomplugin.BotChannelName: route}); err != nil {
			inertia.Flash(r, "error", "WeCom refused the message: "+err.Error())
			return web.RedirectRoute("settings.edit")
		}
	}
	inertia.Flash(r, "status", "Test message sent.")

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
// alerts to the operators' groups: WECOM_BOT_WEBHOOK, or the group
// WECOM_BOT_WEBHOOKS gives the alert's type ("plan.ending=https://...,...").
var botChannel = module.GroupChannel{
	Channel:   wecomplugin.BotChannelName,
	Workspace: loadRoutes,
	Operators: func(env *config.Env) module.GroupRoutes {
		routes := module.GroupRoutes{ByAlert: map[string]any{}}
		if webhook := env.String("WECOM_BOT_WEBHOOK", ""); webhook != "" {
			routes.Default = wecomplugin.BotRoute{Webhook: webhook}
		}
		for alert, webhook := range module.ParseAlertMap(env.String("WECOM_BOT_WEBHOOKS", "")) {
			routes.ByAlert[alert] = wecomplugin.BotRoute{Webhook: webhook}
		}

		return routes
	},
	Message: func(title, body string) any { return botMessage(title, body) },
}

func botMessage(title, body string) wecomplugin.BotMessage {
	return wecomplugin.BotMessage{Title: title, Text: body}
}

// botSection is the groups' form on Settings. Anyone holding a webhook URL
// can post to its group, so only settings managers see them.
var botSection = module.Section{
	Page: "settings",
	Props: func(r *web.Request) (any, error) {
		bot, err := loadBot(r)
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

func masked(webhook string) string {
	if webhook == "" {
		return ""
	}

	return "********"
}
