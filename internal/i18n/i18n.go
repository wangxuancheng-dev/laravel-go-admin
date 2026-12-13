// Package i18n is the app's server-side locale facade: handlers and rules look
// up stable keys (or English catalog text), so a future framework translator
// can replace the catalog without rewriting call sites.
package i18n

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

type contextKey struct{}

type template struct {
	key  string
	re   *regexp.Regexp
	vars []string
}

// Msg returns the English catalog string for key, for use in rule.Message when
// Rules() has no request. Prefer T when a context is available.
func Msg(key string) string {
	if text, ok := messages[key]; ok {
		return text
	}
	return key
}

// En fills the English catalog string for key (for stored / shared text).
func En(key string, kv ...string) string {
	return fill(Msg(key), kv...)
}

// T returns the localized string for key. Odd trailing kv pairs are ignored.
// Missing keys fall back to Msg(key) (English or the key itself).
func T(ctx context.Context, key string, kv ...string) string {
	return fill(lookup(LocaleOf(ctx), key), kv...)
}

// LocaleOf reads the locale middleware put on ctx, or DefaultLocale when unset.
func LocaleOf(ctx context.Context) Locale {
	if ctx != nil {
		if loc, ok := ctx.Value(contextKey{}).(Locale); ok && loc != "" {
			return loc
		}
	}
	return DefaultLocale
}

// WithLocale stores loc on ctx for T / Localize / Fail.
func WithLocale(ctx context.Context, loc Locale) context.Context {
	return context.WithValue(ctx, contextKey{}, Parse(string(loc)))
}

// Detect picks locale from the locale cookie, then Accept-Language.
func Detect(r *web.Request) Locale {
	if c, err := r.Cookie(CookieName); err == nil && c.Value != "" {
		return Parse(c.Value)
	}
	if al := r.Header.Get("Accept-Language"); al != "" {
		if i := strings.IndexAny(al, ",;"); i >= 0 {
			al = al[:i]
		}
		return Parse(al)
	}
	return DefaultLocale
}

// Localize rewrites catalog English (exact or filled from {placeholders}) into
// the request locale. Missing translations fall back to English; unknown text
// is returned unchanged.
func Localize(ctx context.Context, text string) string {
	if text == "" {
		return text
	}
	loc := LocaleOf(ctx)
	key, ok := text, false
	if _, ok = messages[text]; !ok {
		key, ok = byEnglish[text]
	}
	if ok {
		return lookup(loc, key)
	}
	if loc == English {
		return text
	}
	for _, tmpl := range templates {
		m := tmpl.re.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		out := lookup(loc, tmpl.key)
		kv := make([]string, 0, len(tmpl.vars)*2)
		for i, name := range tmpl.vars {
			kv = append(kv, name, fieldLabel(loc, name, m[i+1]))
		}
		return fill(out, kv...)
	}
	return text
}

// Fail is web.Fail after translating validation / input error messages.
func Fail(r *web.Request, err error) *web.Response {
	return web.Fail(localizeErr(r, err))
}

// Invalid is web.Invalid with a catalog key (and optional fill vars).
func Invalid(r *web.Request, field, key string, kv ...string) *web.Response {
	return web.Invalid(field, T(r, key, kv...))
}

// Flash sets an Inertia flash from a catalog key.
func Flash(r *web.Request, bag, key string, kv ...string) {
	inertia.Flash(r, bag, T(r, key, kv...))
}

// FlashText sets an Inertia flash from Text, in the visitor's language.
func FlashText(r *web.Request, bag string, text Text) {
	inertia.Flash(r, bag, text.In(LocaleOf(r)))
}

// InvalidText is web.Invalid with Text, in the visitor's language, such as an
// Error's message.
func InvalidText(r *web.Request, field string, text Text) *web.Response {
	return web.Invalid(field, text.In(LocaleOf(r)))
}

// lookup returns the string for loc, falling back to English when that locale
// has no translation yet. Missing keys return the key itself.
func lookup(loc Locale, key string) string {
	english, ok := messages[key]
	if !ok {
		return key
	}
	if text := translations[loc][key]; text != "" {
		return text
	}
	return english
}

func fill(text string, kv ...string) string {
	for i := 0; i+1 < len(kv); i += 2 {
		text = strings.ReplaceAll(text, "{"+kv[i]+"}", kv[i+1])
	}
	return text
}

// TranslateInput rewrites invalid's messages into ctx's locale in place. The
// app's error Render hook calls it, so a handler that fails with r.Validate's
// error still answers in the visitor's language.
func TranslateInput(ctx context.Context, invalid *web.InputError) {
	for i := range invalid.Fields {
		for j, msg := range invalid.Fields[i].Messages {
			invalid.Fields[i].Messages[j] = Localize(ctx, msg)
		}
	}
}

func localizeErr(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	var input *web.InputError
	if !errors.As(err, &input) || input == nil {
		return err
	}
	fields := make(validation.Errors, len(input.Fields))
	for i, f := range input.Fields {
		msgs := make([]string, len(f.Messages))
		for j, msg := range f.Messages {
			msgs[j] = Localize(ctx, msg)
		}
		fields[i] = validation.FieldError{Field: f.Field, Messages: msgs}
	}
	return &web.InputError{Fields: fields, Bag: input.Bag}
}

func compileTemplates() []template {
	var out []template
	for key, english := range messages {
		if !strings.Contains(english, "{") {
			continue
		}
		re, vars, ok := templateRegexp(english)
		if !ok {
			continue
		}
		out = append(out, template{key: key, re: re, vars: vars})
	}
	return out
}

func templateRegexp(tmpl string) (*regexp.Regexp, []string, bool) {
	var b strings.Builder
	var vars []string
	b.WriteByte('^')
	rest := tmpl
	for {
		start := strings.IndexByte(rest, '{')
		if start < 0 {
			b.WriteString(regexp.QuoteMeta(rest))
			break
		}
		end := strings.IndexByte(rest[start:], '}')
		if end < 0 {
			return nil, nil, false
		}
		end += start
		b.WriteString(regexp.QuoteMeta(rest[:start]))
		name := rest[start+1 : end]
		if name == "" {
			return nil, nil, false
		}
		vars = append(vars, name)
		b.WriteString("(.+?)")
		rest = rest[end+1:]
	}
	b.WriteByte('$')
	re, err := regexp.Compile("(?s)" + b.String())
	if err != nil {
		return nil, nil, false
	}
	return re, vars, true
}
