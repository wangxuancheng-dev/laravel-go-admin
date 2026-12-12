package i18n

import "strings"

type Locale string

const (
	English Locale = "en"
	Chinese Locale = "zh"

	// DefaultLocale is used when cookie / Accept-Language is missing or unknown.
	DefaultLocale = Chinese

	// CookieName is a plain (unencrypted) cookie the locale switcher sets so
	// the server can match the visitor's UI language.
	CookieName = "locale"
)

// localeDef is one supported UI language. Add a row here (and Rest / field
// labels as needed) when introducing a language; Parse and Localize read
// from this table.
type localeDef struct {
	Code        Locale
	Match       []string          // cookie / Accept-Language prefixes
	FieldLabels map[string]string // English field words → localized labels
}

// supported is the single registry of server locales. English needs no
// messages or field labels (source text is English).
var supported = []localeDef{
	{Code: English, Match: []string{"en"}},
	{Code: Chinese, Match: []string{"zh"}, FieldLabels: fieldLabelsZh},
}

var byCode map[Locale]localeDef

func initLocales() {
	byCode = make(map[Locale]localeDef, len(supported))
	for _, def := range supported {
		byCode[def.Code] = def
	}
}

// Parse maps a cookie / header / Accept-Language tag to a registered locale.
func Parse(raw string) Locale {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return DefaultLocale
	}
	for _, def := range supported {
		for _, prefix := range def.Match {
			if raw == prefix || strings.HasPrefix(raw, prefix+"-") {
				return def.Code
			}
		}
	}
	return DefaultLocale
}

func fieldLabel(loc Locale, placeholder, value string) string {
	if placeholder != "field" {
		return value
	}
	def, ok := byCode[loc]
	if !ok || def.FieldLabels == nil {
		return value
	}
	if label, ok := def.FieldLabels[value]; ok {
		return label
	}
	return value
}
