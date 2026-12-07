package dingtalk

import (
	"context"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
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
	dingtalkplugin "plugins/dingtalk"
)

const (
	// KeyBotWebhook is the default group's webhook; KeyBotWebhook + "." +
	// an alert type is that alert's own group.
	KeyBotWebhook = "dingtalk_bot_webhook"
	// KeyBotSecret holds a group's signing secret encrypted with APP_KEY,
	// under the same suffix as its webhook.
	KeyBotSecret = "dingtalk_bot_secret"
)

func webhookKey(alert string) string { return suffixed(KeyBotWebhook, alert) }
func secretKey(alert string) string  { return suffixed(KeyBotSecret, alert) }

func suffixed(key, alert string) string {
	if alert == "" {
		return key
	}
	return key + "." + alert
}

// Bot is the workspace's DingTalk groups: team alerts such as a plan ending
// are posted to the group set for their type, else to the default group, as
// well as to each user.
type Bot struct {
	Webhook   string     `json:"webhook"`
	HasSecret bool       `json:"has_secret"`
	Alerts    []AlertBot `json:"alerts"`
}

// AlertBot is the group for one alert type; an empty webhook uses the
// default group.
type AlertBot struct {
	Alert     string `json:"alert"`
	Webhook   string `json:"webhook"`
	HasSecret bool   `json:"has_secret"`
}

func loadBot(ctx context.Context) (Bot, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Bot{}, err
	}
	bot := Bot{Webhook: values[KeyBotWebhook], HasSecret: values[KeyBotSecret] != "", Alerts: []AlertBot{}}
	for _, alert := range module.GroupAlerts(module.Tenant) {
		bot.Alerts = append(bot.Alerts, AlertBot{
			Alert:     alert,
			Webhook:   values[webhookKey(alert)],
			HasSecret: values[secretKey(alert)] != "",
		})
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
	if routes.Default, err = savedRoute(ctx, values, ""); err != nil {
		return module.GroupRoutes{}, err
	}
	for _, alert := range module.GroupAlerts(module.Tenant) {
		route, err := savedRoute(ctx, values, alert)
		if err != nil {
			return module.GroupRoutes{}, err
		}
		if route != nil {
			routes.ByAlert[alert] = route
		}
	}
	return routes, nil
}

// savedRoute returns the group saved for alert ("" for the default), or nil.
func savedRoute(ctx context.Context, values map[string]string, alert string) (any, error) {
	route := dingtalkplugin.BotRoute{Webhook: values[webhookKey(alert)]}
	if route.Webhook == "" {
		return nil, nil
	}
	if sealed := values[secretKey(alert)]; sealed != "" {
		secret, err := crypt.DecryptString(ctx, sealed)
		if err != nil {
			return nil, err
		}
		route.Secret = secret
	}
	return route, nil
}

// BotForm leaves a saved secret alone when its Secret is empty, so the page
// never has to send it back.
type BotForm struct {
	Webhook     string         `json:"webhook"`
	Secret      string         `json:"secret"`
	ClearSecret bool           `json:"clear_secret"`
	Alerts      []AlertBotForm `json:"alerts"`
}

func (f *BotForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Webhook, rule.Max(300), rule.Func(validWebhook)),
		rule.Field(&f.Secret, rule.Max(200)),
		rule.Field(&f.Alerts, rule.Max(50)),
	)
}

// AlertBotForm is one alert's group. An empty webhook clears it, secret
// included.
type AlertBotForm struct {
	Alert   string `json:"alert"`
	Webhook string `json:"webhook"`
	Secret  string `json:"secret"`
}

func (a *AlertBotForm) Rules() validation.Rules {
	return validation.For(a,
		rule.Field(&a.Alert, rule.Required, rule.In(module.GroupAlerts(module.Tenant)...)),
		rule.Field(&a.Webhook, rule.Max(300), rule.Func(validWebhook)),
		rule.Field(&a.Secret, rule.Max(200)),
	)
}

func validWebhook(_ context.Context, field validation.Field) error {
	if value := field.String(); value != "" && !dingtalkplugin.ValidWebhook(value) {
		return field.Fail("Use the webhook URL of a DingTalk custom bot.")
	}
	return nil
}

func saveBot(ctx context.Context, form *BotForm) error {
	values := map[string]string{}
	if err := putGroup(ctx, values, "", form.Webhook, form.Secret, form.ClearSecret); err != nil {
		return err
	}
	for _, alert := range module.GroupAlerts(module.Tenant) {
		values[webhookKey(alert)], values[secretKey(alert)] = "", ""
	}
	for _, a := range form.Alerts {
		delete(values, secretKey(a.Alert))
		if err := putGroup(ctx, values, a.Alert, a.Webhook, a.Secret, false); err != nil {
			return err
		}
	}
	return settings.PutMany(ctx, values)
}

// putGroup sets one group's values, keeping its saved secret unless a new
// one is given, it's cleared, or the group is.
func putGroup(ctx context.Context, values map[string]string, alert, webhook, secret string, clearSecret bool) error {
	values[webhookKey(alert)] = webhook
	switch {
	case webhook == "" || clearSecret:
		values[secretKey(alert)] = ""
	case secret != "":
		sealed, err := crypt.EncryptString(ctx, secret)
		if err != nil {
			return err
		}
		values[secretKey(alert)] = sealed
	}
	return nil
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
	inertia.Flash(r, "status", "DingTalk group saved.")
	return web.RedirectRoute("settings.edit")
}

// StoreBotTest posts a test message to every saved group, so a wrong
// webhook or secret shows up now rather than when an alert is lost.
func StoreBotTest(r *web.Request) *web.Response {
	routes, err := loadRoutes(r)
	if err != nil {
		return web.Fail(err)
	}
	groups := routes.All()
	if len(groups) == 0 {
		inertia.Flash(r, "error", "Save a DingTalk group webhook first.")
		return web.RedirectRoute("settings.edit")
	}
	site, _ := settings.Get(r, settings.KeySiteName, "")
	notice := notifications.GroupNotice{Message: botMessage("Test message", strings.TrimSpace(site+" can post to this group."))}
	for _, route := range groups {
		if err := notification.Send(r, notice, notification.Routes{dingtalkplugin.BotChannelName: route}); err != nil {
			inertia.Flash(r, "error", "DingTalk refused the message: "+err.Error())
			return web.RedirectRoute("settings.edit")
		}
	}
	inertia.Flash(r, "status", "Test message sent.")
	return web.RedirectRoute("settings.edit")
}

func botChanges(bot Bot) map[string]any {
	changes := map[string]any{KeyBotWebhook: bot.Webhook, "dingtalk_bot_signed": bot.HasSecret}
	for _, a := range bot.Alerts {
		changes[webhookKey(a.Alert)] = a.Webhook
		changes["dingtalk_bot_signed."+a.Alert] = a.HasSecret
	}
	return changes
}

// botChannel posts team alerts to the workspace's groups, and platform
// alerts to the operators' groups: DINGTALK_BOT_WEBHOOK, or the group
// DINGTALK_BOT_WEBHOOKS gives the alert's type ("plan.ending=https://...,..."),
// signed with DINGTALK_BOT_SECRET or DINGTALK_BOT_SECRETS in the same form.
var botChannel = module.GroupChannel{
	Channel:   dingtalkplugin.BotChannelName,
	Workspace: loadRoutes,
	Operators: func(env *config.Env) module.GroupRoutes {
		routes := module.GroupRoutes{ByAlert: map[string]any{}}
		if webhook := env.String("DINGTALK_BOT_WEBHOOK", ""); webhook != "" {
			routes.Default = dingtalkplugin.BotRoute{Webhook: webhook, Secret: env.String("DINGTALK_BOT_SECRET", "")}
		}
		secrets := module.ParseAlertMap(env.String("DINGTALK_BOT_SECRETS", ""))
		for alert, webhook := range module.ParseAlertMap(env.String("DINGTALK_BOT_WEBHOOKS", "")) {
			routes.ByAlert[alert] = dingtalkplugin.BotRoute{Webhook: webhook, Secret: secrets[alert]}
		}
		return routes
	},
	Message: func(title, body string) any { return botMessage(title, body) },
}

func botMessage(title, body string) dingtalkplugin.BotMessage {
	return dingtalkplugin.BotMessage{Title: title, Text: body}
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
