// Package i18n is what the app adds to go.laravel.com/lang: stored copy
// (Text) that keeps its English text and fills so each reader sees it in
// their own language, flash and field-error helpers, and the locale the
// visitor picked. Translate text in hand with lang.Get.
package i18n

import (
	"context"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"
)

// En is text with its :placeholders filled, in English, for logs and tests
// that have no application context.
func En(text string, kv ...string) string {
	return Key(text, kv...).String()
}

// LocaleOf is ctx's language: the one middleware chose, or APP_LOCALE.
func LocaleOf(ctx context.Context) Locale {
	return Parse(lang.Locale(ctx))
}

// WithLocale returns ctx in loc; queued work started from it keeps loc.
func WithLocale(ctx context.Context, loc Locale) context.Context {
	return lang.WithLocale(ctx, string(loc))
}

// Detect picks the locale cookie the UI switcher sets, then Accept-Language.
func Detect(r *web.Request) Locale {
	if c, err := r.Cookie(CookieName); err == nil && c.Value != "" {
		return Parse(c.Value)
	}
	return Parse(preferred(r).PreferredLocale())
}

// preferred lets every Chinese tag fall back to zh, as Parse does: the
// framework gives zh-TW and zh-HK no zh fallback.
func preferred(r *web.Request) *web.Request {
	header := strings.Join(r.Header.Values("Accept-Language"), ",")
	if slices.Contains(locales, "zh-hant") || !strings.Contains(strings.ToLower(header), "zh") {
		return r
	}
	entries := strings.Split(header, ",")
	for i, entry := range entries {
		tag, params, weighted := strings.Cut(entry, ";")
		tag = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(tag)), "_", "-")
		if strings.HasPrefix(tag, "zh-") && !slices.Contains(locales, Locale(tag)) {
			entries[i] = string(Chinese)
			if weighted {
				entries[i] += ";" + params
			}
		}
	}
	copied := r.WithContext(r.Context())
	copied.Header = r.Header.Clone()
	copied.Header.Set("Accept-Language", strings.Join(entries, ","))
	return copied
}

// Invalid is web.Invalid with text translated (and :placeholders filled).
func Invalid(r *web.Request, field, text string, kv ...string) *web.Response {
	return web.Invalid(field, lang.Get(r, text, pairs(kv)...))
}

// Flash sets an Inertia flash with text translated (and :placeholders filled).
func Flash(r *web.Request, bag, text string, kv ...string) {
	inertia.Flash(r, bag, lang.Get(r, text, pairs(kv)...))
}

// FlashText sets an Inertia flash from Text, in the visitor's language.
func FlashText(r *web.Request, bag string, text Text) {
	inertia.Flash(r, bag, text.In(r))
}

// InvalidText is web.Invalid with Text, in the visitor's language, such as an
// Error's message.
func InvalidText(r *web.Request, field string, text Text) *web.Response {
	return web.Invalid(field, text.In(r))
}

// TranslateError puts the English in err that reaches the visitor into ctx's
// language in place: messages of field errors built by hand (validation's own
// are already translated and pass through unchanged) and of auth.Deny. The
// app's error Render hook calls it.
func TranslateError(ctx context.Context, err error) {
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		for i := range invalid.Fields {
			for j, msg := range invalid.Fields[i].Messages {
				invalid.Fields[i].Messages[j] = lang.Get(ctx, msg)
			}
		}
	}
	if denial, ok := errors.AsType[*auth.Denial](err); ok && denial.Message != "" {
		denial.Message = lang.Get(ctx, denial.Message)
	}
}

func pairs(kv []string) []any {
	out := make([]any, len(kv)&^1)
	for i := range out {
		out[i] = kv[i]
	}
	return out
}
