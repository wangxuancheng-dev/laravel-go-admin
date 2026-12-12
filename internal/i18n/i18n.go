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

type Locale string

const (
	English Locale = "en"
	Chinese Locale = "zh"

	// CookieName is a plain (unencrypted) cookie the locale switcher sets so
	// the server can match the visitor's UI language.
	CookieName = "locale"
)

type contextKey struct{}

type entry struct {
	En string
	Zh string
	// Add more locale fields here as languages are introduced; text() falls
	// back to En when the requested locale's string is empty.
}

func (e entry) text(loc Locale) string {
	switch loc {
	case Chinese:
		return e.Zh
	default:
		return ""
	}
}

type template struct {
	key  string
	re   *regexp.Regexp
	vars []string
}

// Msg returns the English catalog string for key, for use in rule.Message when
// Rules() has no request. Prefer T when a context is available.
func Msg(key string) string {
	if e, ok := messages[key]; ok {
		return e.En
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

// LocaleOf reads the locale middleware put on ctx, or Chinese when unset.
func LocaleOf(ctx context.Context) Locale {
	if ctx != nil {
		if loc, ok := ctx.Value(contextKey{}).(Locale); ok && loc != "" {
			return loc
		}
	}
	return Chinese
}

// WithLocale stores loc on ctx for T / Localize / Fail.
func WithLocale(ctx context.Context, loc Locale) context.Context {
	return context.WithValue(ctx, contextKey{}, Parse(string(loc)))
}

// Parse maps a cookie / header / Accept-Language tag to en or zh.
func Parse(raw string) Locale {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return Chinese
	}
	if raw == "en" || strings.HasPrefix(raw, "en-") {
		return English
	}
	if raw == "zh" || strings.HasPrefix(raw, "zh-") {
		return Chinese
	}
	return Chinese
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
	return Chinese
}

// Localize rewrites catalog English (exact or filled from {placeholders}) into
// the request locale. Missing translations fall back to English; unknown text
// is returned unchanged.
func Localize(ctx context.Context, text string) string {
	if text == "" {
		return text
	}
	loc := LocaleOf(ctx)
	if loc == English {
		if e, ok := messages[text]; ok {
			return e.En
		}
		return text
	}
	if e, ok := messages[text]; ok {
		return fallback(e.text(loc), e.En)
	}
	if key, ok := byEnglish[text]; ok {
		e := messages[key]
		return fallback(e.text(loc), e.En)
	}
	for _, tmpl := range templates {
		m := tmpl.re.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		e := messages[tmpl.key]
		out := fallback(e.text(loc), e.En)
		kv := make([]string, 0, len(tmpl.vars)*2)
		for i, name := range tmpl.vars {
			kv = append(kv, name, fieldLabel(loc, name, m[i+1]))
		}
		return fill(out, kv...)
	}
	return text
}

func fallback(translated, english string) string {
	if translated != "" {
		return translated
	}
	return english
}

func fieldLabel(loc Locale, placeholder, value string) string {
	if loc == Chinese && placeholder == "field" {
		if label, ok := fieldLabels[value]; ok {
			return label
		}
	}
	return value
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

// FlashText localizes an English catalog sentence (possibly already filled).
func FlashText(r *web.Request, bag, text string) {
	inertia.Flash(r, bag, Localize(r, text))
}

// lookup returns the string for loc, falling back to English when that locale
// has no entry yet (empty translation). Missing keys return the key itself.
func lookup(loc Locale, key string) string {
	e, ok := messages[key]
	if !ok {
		return key
	}
	if loc == English {
		return e.En
	}
	if text := e.text(loc); text != "" {
		return text
	}
	return e.En
}

func fill(text string, kv ...string) string {
	for i := 0; i+1 < len(kv); i += 2 {
		text = strings.ReplaceAll(text, "{"+kv[i]+"}", kv[i+1])
	}
	return text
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
	for key, e := range messages {
		if !strings.Contains(e.En, "{") {
			continue
		}
		re, vars, ok := templateRegexp(e.En)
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
