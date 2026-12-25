package sms

import (
	"context"

	"go.laravel.com/web"

	"app/internal/module"
	smsplugin "plugins/sms"
)

// phoneCodes lets other features (member sign-in) text codes through this
// workspace's gateway, with the same limits as the console's own forms.
var phoneCodes = &module.PhoneCodes{
	Ready: func(ctx context.Context) bool {
		cfg := smsplugin.From(ctx).ConfigFor(ctx)
		return cfg.Enabled() && cfg.CodeTemplate != ""
	},
	Normalize: func(ctx context.Context, phone string) (string, error) {
		return smsplugin.From(ctx).NormalizePhoneContext(ctx, phone)
	},
	Send: func(r *web.Request, purpose, phone string) *web.Response {
		if res := throttleSend(r, phone); res != nil {
			return res
		}
		return textCode(r, purpose, phone, phone)
	},
	Check: func(ctx context.Context, purpose, phone, code string) (bool, error) {
		return codesFor(ctx, purpose, phone).Verify(ctx, code)
	},
}
