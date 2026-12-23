package i18n

import (
	"io/fs"
	"slices"
	"strings"

	"app/lang"
)

type Locale string

const (
	English Locale = "en"
	Chinese Locale = "zh"

	// DefaultLocale is used when cookie / Accept-Language is missing or unknown.
	DefaultLocale = English

	// CookieName is a plain (unencrypted) cookie the locale switcher sets so
	// the server can match the visitor's UI language.
	CookieName = "locale"
)

// locales is English, the language the app is written in, and every
// lang/*.json.
var locales = []Locale{English}

func init() {
	names, err := fs.Glob(lang.Files, "*.json")
	if err != nil {
		panic(err)
	}
	for _, name := range names {
		locales = append(locales, Locale(strings.ReplaceAll(strings.ToLower(strings.TrimSuffix(name, ".json")), "_", "-")))
	}
}

// Codes lists English and every locale with a catalog in lang/.
func Codes() []string {
	out := make([]string, len(locales))
	for i, loc := range locales {
		out[i] = string(loc)
	}
	return out
}

// Parse maps a cookie / header / saved tag to a locale that has a lang file:
// the exact tag first (zh-tw), then its language (zh).
func Parse(raw string) Locale {
	tag := Locale(strings.ReplaceAll(strings.TrimSpace(strings.ToLower(raw)), "_", "-"))
	if slices.Contains(locales, tag) {
		return tag
	}
	if base, _, ok := strings.Cut(string(tag), "-"); ok && slices.Contains(locales, Locale(base)) {
		return Locale(base)
	}
	return DefaultLocale
}
