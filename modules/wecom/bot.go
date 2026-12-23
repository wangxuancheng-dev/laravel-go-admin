package wecom

import (
	"context"
	"strings"

	"go.laravel.com/notification"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	wecomplugin "plugins/wecom"

	"app/authz"
	"app/internal/groupbot"
	"app/internal/i18n"
	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/settings"
	"app/notifications"
	"app/oplog"
)

const (
	// KeyBotWebhook is the default group's webhook; KeyBotWebhook + "." +
	// an alert type is that alert's own group.
	KeyBotWebhook = "wecom_bot_webhook"
	// KeyBotSecret holds a group's signing secret encrypted with APP_KEY,
	// under the same suffix as its webhook.
	KeyBotSecret = "wecom_bot_secret"
)

var botKeys = groupbot.Keys{Webhook: KeyBotWebhook, Secret: KeyBotSecret}

// Bot is the workspace's WeCom groups: team alerts such as a plan ending are
// posted to the group set for their type, else to the default group, as well
// as to each user.
type Bot = groupbot.Bot

// AlertBot is the group for one alert type; an empty webhook uses the
// default group.
type AlertBot = groupbot.AlertBot

func loadBot(ctx context.Context, scope module.Scope) (Bot, error) {
	return groupbot.Load(ctx, scope, botKeys)
}

// loadRoutes returns where posts go for each alert in scope.
func loadRoutes(ctx context.Context, scope module.Scope) (module.GroupRoutes, error) {
	return groupbot.LoadRoutes(ctx, scope, botKeys, func(webhook, _ string) any {
		return wecomplugin.BotRoute{Webhook: webhook}
	})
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
	alerts := make([]groupbot.AlertInput, len(form.Alerts))
	for i, a := range form.Alerts {
		alerts[i] = groupbot.AlertInput{Alert: a.Alert, Webhook: a.Webhook}
	}
	return groupbot.Save(ctx, scope, botKeys, groupbot.SaveInput{Webhook: form.Webhook, Alerts: alerts})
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
	i18n.Flash(r, "status", "WeCom group saved.")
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
		i18n.Flash(r, "error", "Save a WeCom group webhook first.")
		return redirectSettings(r)
	}
	site, _ := settings.Get(r, settings.KeySiteName, "")
	notice := notifications.GroupNotice{Message: botMessage("Test message", strings.TrimSpace(site+" can post to this group."))}
	for _, route := range groups {
		if err := notification.Send(r, notice, notification.Routes{wecomplugin.BotChannelName: route}); err != nil {
			i18n.Flash(r, "error", "WeCom refused the message: :detail", "detail", err.Error())
			return redirectSettings(r)
		}
	}
	i18n.Flash(r, "status", "Test message sent.")
	return redirectSettings(r)
}

func redirectSettings(r *web.Request) *web.Response {
	if tenancy.ScopeOf(r) == module.Platform {
		return web.RedirectRoute("platform.settings.edit")
	}
	return web.RedirectRoute("settings.edit")
}

func botChanges(bot Bot) map[string]any {
	return groupbot.Changes(bot, botKeys, "wecom_bot_signed")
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
		Page:  "settings",
		Label: "WeCom",
		Props: func(r *web.Request) (any, error) {
			bot, err := loadBot(r, scope)
			if err != nil {
				return nil, err
			}
			if !authz.Can(r, "settings.manage") {
				bot.Webhook = groupbot.MaskWebhook(bot.Webhook)
				for i := range bot.Alerts {
					bot.Alerts[i].Webhook = groupbot.MaskWebhook(bot.Alerts[i].Webhook)
				}
			}
			return map[string]any{"bot": bot}, nil
		},
	}
}

var botSection = botSectionFor(module.Tenant)
var platformBotSection = botSectionFor(module.Platform)
