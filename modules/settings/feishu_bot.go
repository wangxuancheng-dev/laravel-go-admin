package settings

import (
	"context"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/inertia"
	"go.laravel.com/notification"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/notifications"
	"app/oplog"
	"plugins/feishu"
)

const (
	KeyFeishuBotWebhook = "feishu_bot_webhook"
	// KeyFeishuBotSecret holds the signing secret encrypted with APP_KEY.
	KeyFeishuBotSecret = "feishu_bot_secret"
)

// FeishuBot is the workspace's Feishu group: team alerts such as a plan
// ending are posted there as well as to each user.
type FeishuBot struct {
	Webhook   string `json:"webhook"`
	HasSecret bool   `json:"has_secret"`
}

// LoadFeishuBotRoute returns the workspace's group bot, or the zero route
// when none is set.
func LoadFeishuBotRoute(ctx context.Context) (feishu.BotRoute, error) {
	values, err := Map(ctx)
	if err != nil {
		return feishu.BotRoute{}, err
	}
	route := feishu.BotRoute{Webhook: values[KeyFeishuBotWebhook]}
	if route.Webhook == "" {
		return feishu.BotRoute{}, nil
	}
	if sealed := values[KeyFeishuBotSecret]; sealed != "" {
		if route.Secret, err = crypt.DecryptString(ctx, sealed); err != nil {
			return feishu.BotRoute{}, err
		}
	}
	return route, nil
}

func loadFeishuBot(ctx context.Context) (FeishuBot, error) {
	values, err := Map(ctx)
	if err != nil {
		return FeishuBot{}, err
	}
	return FeishuBot{Webhook: values[KeyFeishuBotWebhook], HasSecret: values[KeyFeishuBotSecret] != ""}, nil
}

// FeishuBotForm leaves the saved secret alone when Secret is empty, so the
// page never has to send it back.
type FeishuBotForm struct {
	Webhook     string `json:"webhook"`
	Secret      string `json:"secret"`
	ClearSecret bool   `json:"clear_secret"`
}

func (f *FeishuBotForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Webhook, rule.Max(300), rule.Func(feishuWebhook)),
		rule.Field(&f.Secret, rule.Max(200)),
	)
}

func feishuWebhook(_ context.Context, field validation.Field) error {
	if value := field.String(); value != "" && !feishu.ValidWebhook(value) {
		return field.Fail("Use the webhook URL of a Feishu or Lark custom bot.")
	}
	return nil
}

func saveFeishuBot(ctx context.Context, form *FeishuBotForm) error {
	values := map[string]string{KeyFeishuBotWebhook: form.Webhook}
	switch {
	case form.Webhook == "" || form.ClearSecret:
		values[KeyFeishuBotSecret] = ""
	case form.Secret != "":
		sealed, err := crypt.EncryptString(ctx, form.Secret)
		if err != nil {
			return err
		}
		values[KeyFeishuBotSecret] = sealed
	}
	return PutMany(ctx, values)
}

func UpdateFeishuBot(r *web.Request) *web.Response {
	form, err := r.Validate[FeishuBotForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := loadFeishuBot(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := saveFeishuBot(r, &form); err != nil {
		return web.Fail(err)
	}
	after, err := loadFeishuBot(r)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, feishuBotChanges(before), feishuBotChanges(after))
	inertia.Flash(r, "status", "Feishu group saved.")
	return web.RedirectRoute("settings.edit")
}

// StoreFeishuBotTest posts a test message to the saved group.
func StoreFeishuBotTest(r *web.Request) *web.Response {
	route, err := LoadFeishuBotRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if route.Webhook == "" {
		inertia.Flash(r, "error", "Save a Feishu group webhook first.")
		return web.RedirectRoute("settings.edit")
	}
	site, _ := Get(r, KeySiteName, "")
	notice := notifications.GroupNotice{
		Title: "Test message",
		Body:  strings.TrimSpace(site + " can post to this group."),
	}
	if err := notification.Send(r, notice, notifications.FeishuGroup(route)); err != nil {
		inertia.Flash(r, "error", "Feishu refused the message: "+err.Error())
		return web.RedirectRoute("settings.edit")
	}
	inertia.Flash(r, "status", "Test message sent.")
	return web.RedirectRoute("settings.edit")
}

func feishuBotChanges(bot FeishuBot) map[string]any {
	return map[string]any{KeyFeishuBotWebhook: bot.Webhook, "feishu_bot_signed": bot.HasSecret}
}
