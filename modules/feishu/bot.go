package feishu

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
	feishuplugin "plugins/feishu"
)

const (
	KeyBotWebhook = "feishu_bot_webhook"
	// KeyBotSecret holds the signing secret encrypted with APP_KEY.
	KeyBotSecret = "feishu_bot_secret"
)

// Bot is the workspace's Feishu group: team alerts such as a plan
// ending are posted there as well as to each user.
type Bot struct {
	Webhook   string `json:"webhook"`
	HasSecret bool   `json:"has_secret"`
}

// loadBotRoute returns the workspace's group bot, or the zero route when
// none is set.
func loadBotRoute(ctx context.Context) (feishuplugin.BotRoute, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return feishuplugin.BotRoute{}, err
	}
	route := feishuplugin.BotRoute{Webhook: values[KeyBotWebhook]}
	if route.Webhook == "" {
		return feishuplugin.BotRoute{}, nil
	}
	if sealed := values[KeyBotSecret]; sealed != "" {
		if route.Secret, err = crypt.DecryptString(ctx, sealed); err != nil {
			return feishuplugin.BotRoute{}, err
		}
	}
	return route, nil
}

func loadBot(ctx context.Context) (Bot, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Bot{}, err
	}
	return Bot{Webhook: values[KeyBotWebhook], HasSecret: values[KeyBotSecret] != ""}, nil
}

// BotForm leaves the saved secret alone when Secret is empty, so the
// page never has to send it back.
type BotForm struct {
	Webhook     string `json:"webhook"`
	Secret      string `json:"secret"`
	ClearSecret bool   `json:"clear_secret"`
}

func (f *BotForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Webhook, rule.Max(300), rule.Func(validWebhook)),
		rule.Field(&f.Secret, rule.Max(200)),
	)
}

func validWebhook(_ context.Context, field validation.Field) error {
	if value := field.String(); value != "" && !feishuplugin.ValidWebhook(value) {
		return field.Fail("Use the webhook URL of a Feishu or Lark custom bot.")
	}
	return nil
}

func saveBot(ctx context.Context, form *BotForm) error {
	values := map[string]string{KeyBotWebhook: form.Webhook}
	switch {
	case form.Webhook == "" || form.ClearSecret:
		values[KeyBotSecret] = ""
	case form.Secret != "":
		sealed, err := crypt.EncryptString(ctx, form.Secret)
		if err != nil {
			return err
		}
		values[KeyBotSecret] = sealed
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
	inertia.Flash(r, "status", "Feishu group saved.")
	return web.RedirectRoute("settings.edit")
}

// StoreBotTest posts a test message to the saved group.
func StoreBotTest(r *web.Request) *web.Response {
	route, err := loadBotRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if route.Webhook == "" {
		inertia.Flash(r, "error", "Save a Feishu group webhook first.")
		return web.RedirectRoute("settings.edit")
	}
	site, _ := settings.Get(r, settings.KeySiteName, "")
	notice := notifications.GroupNotice{Message: botMessage("Test message", strings.TrimSpace(site+" can post to this group."))}
	if err := notification.Send(r, notice, notification.Routes{feishuplugin.BotChannelName: route}); err != nil {
		inertia.Flash(r, "error", "Feishu refused the message: "+err.Error())
		return web.RedirectRoute("settings.edit")
	}
	inertia.Flash(r, "status", "Test message sent.")
	return web.RedirectRoute("settings.edit")
}

func botChanges(bot Bot) map[string]any {
	return map[string]any{KeyBotWebhook: bot.Webhook, "feishu_bot_signed": bot.HasSecret}
}

// botChannel posts team alerts to the workspace's group, and platform alerts
// to the operators' group in FEISHU_BOT_WEBHOOK.
var botChannel = module.GroupChannel{
	Channel: feishuplugin.BotChannelName,
	Workspace: func(ctx context.Context) (any, error) {
		route, err := loadBotRoute(ctx)
		if err != nil || route.Webhook == "" {
			return nil, err
		}
		return route, nil
	},
	Operators: func(env *config.Env) any {
		route := feishuplugin.BotRoute{
			Webhook: env.String("FEISHU_BOT_WEBHOOK", ""),
			Secret:  env.String("FEISHU_BOT_SECRET", ""),
		}
		if route.Webhook == "" {
			return nil
		}
		return route
	},
	Message: func(title, body string) any { return botMessage(title, body) },
}

func botMessage(title, body string) feishuplugin.BotMessage {
	return feishuplugin.BotMessage{Title: title, Text: body}
}

// botSection is the group's form on Settings. Anyone holding the webhook
// URL can post to the group, so only settings managers see it.
var botSection = module.Section{
	Page: "settings",
	Props: func(r *web.Request) (any, error) {
		bot, err := loadBot(r)
		if err != nil {
			return nil, err
		}
		if !authz.Can(r, "settings.manage") && bot.Webhook != "" {
			bot.Webhook = "********"
		}
		return map[string]any{"bot": bot}, nil
	},
}
