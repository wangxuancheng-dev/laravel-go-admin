package i18n

import (
	"encoding/json"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"

	"app/lang"
)

func TestParse(t *testing.T) {
	t.Parallel()

	cases := map[string]Locale{
		"": "en", "ZH": "zh", "zh-CN": "zh", "zh_CN": "zh", "en": "en", "en-US": "en", "fr": "en",
	}
	for raw, want := range cases {
		if got := Parse(raw); got != want {
			t.Fatalf("Parse(%q) = %q, want %q", raw, got, want)
		}
	}
}

// Every translation must keep its English text's :placeholders: a dropped
// placeholder loses the value. A colon after a letter, digit or colon
// (user:password, HH:MM, https://) isn't one.
var placeholder = regexp.MustCompile(`(?:^|[^A-Za-z0-9:]):([a-z_]+)`)

func TestLangFilesKeepPlaceholders(t *testing.T) {
	t.Parallel()

	names, err := fs.Glob(lang.Files, "*.json")
	if err != nil {
		t.Fatal(err)
	}
	placeholders := func(s string) string {
		var found []string
		for _, m := range placeholder.FindAllStringSubmatch(s, -1) {
			found = append(found, m[1])
		}
		slices.Sort(found)
		return strings.Join(slices.Compact(found), " ")
	}
	for _, name := range names {
		raw, err := fs.ReadFile(lang.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		var entries map[string]any
		if err := json.Unmarshal(raw, &entries); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for english, entry := range entries {
			text, ok := entry.(string) // plural forms are framework messages
			if !ok || text == "" {
				continue
			}
			if placeholders(text) != placeholders(english) {
				t.Errorf("%s: %q has placeholders %q, its English %q", name, text, placeholders(text), placeholders(english))
			}
		}
	}
}
