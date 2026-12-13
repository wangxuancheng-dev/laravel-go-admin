package i18n

import (
	"encoding/json"
	"fmt"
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

	fieldPrefix = "field."
)

var (
	// messages maps key → English (lang/en.json). The English doubles as
	// rule.Message text and as the stored form, so Localize can rewrite it
	// without keys on the wire.
	messages     map[string]string
	translations map[Locale]map[string]string // key → text, per non-English locale
	fieldLabels  map[Locale]map[string]string // English field word → label
	locales      []Locale                     // every lang/*.json, English included
	byEnglish    map[string]string
	templates    []template
)

func init() {
	load(lang.Files)
}

// load reads one flat JSON file per locale; the file name is the locale code.
func load(files fs.FS) {
	names, err := fs.Glob(files, "*.json")
	if err != nil {
		panic(err)
	}
	translations = map[Locale]map[string]string{}
	fieldLabels = map[Locale]map[string]string{}
	locales = nil
	for _, name := range names {
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			panic(err)
		}
		var texts map[string]string
		if err := json.Unmarshal(raw, &texts); err != nil {
			panic(fmt.Sprintf("lang/%s: %v", name, err))
		}
		code := Locale(strings.ToLower(strings.TrimSuffix(name, ".json")))
		locales = append(locales, code)
		if code == English {
			messages = texts
			continue
		}
		labels := map[string]string{}
		for key, text := range texts {
			if word, ok := strings.CutPrefix(key, fieldPrefix); ok {
				labels[word] = text
				delete(texts, key)
			}
		}
		translations[code], fieldLabels[code] = texts, labels
	}
	if messages == nil {
		panic("lang/en.json is missing")
	}

	byEnglish = make(map[string]string, len(messages))
	for key, english := range messages {
		if english != "" && !strings.Contains(english, "{") {
			byEnglish[english] = key
		}
	}
	templates = compileTemplates()
}

// Codes lists every locale with a catalog in lang/, English included.
func Codes() []string {
	out := make([]string, len(locales))
	for i, loc := range locales {
		out[i] = string(loc)
	}
	return out
}

// Parse maps a cookie / header / Accept-Language tag to a locale that has a
// lang file: the exact tag first (zh-TW), then its language (zh).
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

func fieldLabel(loc Locale, placeholder, value string) string {
	if placeholder != "field" {
		return value
	}
	if label, ok := fieldLabels[loc][value]; ok {
		return label
	}
	return value
}
