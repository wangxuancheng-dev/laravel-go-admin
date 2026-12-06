package settings

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/features"
	"app/oplog"
)

type Form struct {
	SiteName        string `json:"site_name"`
	SupportEmail    string `json:"support_email" transform:"lowercase"`
	DefaultTimezone string `json:"default_timezone"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.SiteName, rule.Required, rule.Max(100)),
		rule.Field(&f.SupportEmail, rule.Email, rule.Max(150)),
		rule.Field(&f.DefaultTimezone, rule.Required, rule.In("UTC", "Asia/Shanghai")),
	)
}

func (f *Form) values() map[string]string {
	return map[string]string{
		KeySiteName:     f.SiteName,
		KeySupportEmail: f.SupportEmail,
		KeyDefaultTz:    f.DefaultTimezone,
	}
}

// save is shared by the web and API handlers; it returns the values it replaced.
func save(ctx context.Context, form *Form) (map[string]string, error) {
	before, _ := general(ctx)
	return before, PutMany(ctx, form.values())
}

// general returns the settings the main form edits, and not the sections
// with their own forms, such as the Feishu group's webhook and secret.
func general(ctx context.Context) (map[string]string, error) {
	values, err := Map(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]string{
		KeySiteName:     values[KeySiteName],
		KeySupportEmail: values[KeySupportEmail],
		KeyDefaultTz:    values[KeyDefaultTz],
	}, nil
}

func anyValues(values map[string]string) map[string]any {
	out := make(map[string]any, len(values))
	for k, v := range values {
		out[k] = v
	}
	return out
}

func Edit(r *web.Request) *web.Response {
	values, err := general(r)
	if err != nil {
		return web.Fail(err)
	}
	watermark, err := LoadWatermark(r)
	if err != nil {
		return web.Fail(err)
	}
	bot, err := loadFeishuBot(r)
	if err != nil {
		return web.Fail(err)
	}
	server, _, err := LoadMailServer(r)
	if err != nil {
		return web.Fail(err)
	}
	// Anyone holding the webhook URL can post to the group...
	if !authz.Can(r, "settings.manage") && bot.Webhook != "" {
		bot.Webhook = "********"
	}
	return inertia.Render("admin/settings/Edit", inertia.Props{
		"settings":  values,
		"watermark": watermark,
		// Without media protection the tenant has nothing to stamp.
		"watermark_enabled": features.Enabled(r, features.MediaProtect),
		"feishu_bot":        bot,
		"mail_server":       server,
		// The section shows only on plans with custom mail.
		"mail_server_enabled": features.Enabled(r, features.CustomMail),
	})
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := save(r, &form)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, anyValues(before), anyValues(form.values()))
	inertia.Flash(r, "status", "Settings saved.")
	return web.RedirectRoute("settings.edit")
}

func APIShow(r *web.Request) *web.Response {
	values, err := general(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(values)
}

func APIUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := save(r, &form); err != nil {
		return web.Fail(err)
	}
	return web.JSON(form.values())
}
