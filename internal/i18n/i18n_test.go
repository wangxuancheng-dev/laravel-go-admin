package i18n

import (
	"context"
	"encoding/json"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"app/lang"
)

func TestMsgAndT(t *testing.T) {
	t.Parallel()

	if got := Msg("members.signed_in"); got != "Signed in." {
		t.Fatalf("Msg = %q", got)
	}
	if got := Msg("missing.key"); got != "missing.key" {
		t.Fatalf("missing Msg = %q", got)
	}

	zh := WithLocale(context.Background(), Chinese)
	if got := T(zh, "members.signed_in"); got != "已登录。" {
		t.Fatalf("zh T = %q", got)
	}
	en := WithLocale(context.Background(), English)
	if got := T(en, "members.signed_in"); got != "Signed in." {
		t.Fatalf("en T = %q", got)
	}
	if got := T(zh, "validation.password_min", "min", "10"); got != "密码至少需要 10 个字符。" {
		t.Fatalf("fill = %q", got)
	}
}

func TestLocalizeByEnglish(t *testing.T) {
	t.Parallel()

	zh := WithLocale(context.Background(), Chinese)
	if got := Localize(zh, Msg("members.credentials")); got != "邮箱或密码错误。" {
		t.Fatalf("Localize = %q", got)
	}
	en := WithLocale(context.Background(), English)
	if got := Localize(en, Msg("members.credentials")); got != "These credentials do not match our records." {
		t.Fatalf("en Localize = %q", got)
	}
	if got := Localize(zh, "not in catalog"); got != "not in catalog" {
		t.Fatalf("unknown = %q", got)
	}
}

func TestLocalizeFilledTemplate(t *testing.T) {
	t.Parallel()

	zh := WithLocale(context.Background(), Chinese)
	enText := En("ops.backup_written", "name", "20261203.sqlite")
	if got := Localize(zh, enText); got != "已写入备份 20261203.sqlite。" {
		t.Fatalf("template Localize = %q", got)
	}
	if got := Localize(zh, "The email field is required."); got != "邮箱不能为空。" {
		t.Fatalf("framework required = %q", got)
	}
}

// Not parallel: it adds a key to the shared catalog that parallel tests read.
func TestMissingTranslationFallsBackToEnglish(t *testing.T) {
	key := "test.fallback_only_en"
	messages[key] = "English only."
	t.Cleanup(func() { delete(messages, key) })

	zh := WithLocale(context.Background(), Chinese)
	if got := T(zh, key); got != "English only." {
		t.Fatalf("T fallback = %q", got)
	}
	if got := Localize(zh, "English only."); got != "English only." {
		t.Fatalf("Localize fallback = %q", got)
	}
}

func TestParse(t *testing.T) {
	t.Parallel()

	cases := map[string]Locale{
		"": "en", "ZH": "zh", "zh-CN": "zh", "en": "en", "en-US": "en", "fr": "en",
	}
	for raw, want := range cases {
		if got := Parse(raw); got != want {
			t.Fatalf("Parse(%q) = %q, want %q", raw, got, want)
		}
	}
}

// Not parallel: it swaps the loaded catalog, and parallel tests only start
// once the sequential ones are done.
func TestLoadReadsEveryLangFile(t *testing.T) {
	t.Cleanup(func() { load(lang.Files) })
	load(fstest.MapFS{
		"en.json":    {Data: []byte(`{"demo.hello": "Hello.", "demo.only_en": "Only English.", "demo.required": "The {field} field is required."}`)},
		"vi.json":    {Data: []byte(`{"demo.hello": "Xin chào.", "demo.required": "{field} là bắt buộc.", "field.amount": "Số tiền"}`)},
		"zh.json":    {Data: []byte(`{"demo.hello": "你好。"}`)},
		"zh-TW.json": {Data: []byte(`{"demo.hello": "你好！"}`)},
	})

	for raw, want := range map[string]Locale{"vi-VN": "vi", "zh-TW": "zh-tw", "zh_tw": "zh-tw", "zh-CN": "zh", "fr": DefaultLocale} {
		if got := Parse(raw); got != want {
			t.Fatalf("Parse(%q) = %q, want %q", raw, got, want)
		}
	}
	vi := WithLocale(context.Background(), "vi")
	if got := T(vi, "demo.hello"); got != "Xin chào." {
		t.Fatalf("vi T = %q", got)
	}
	if got := T(vi, "demo.only_en"); got != "Only English." {
		t.Fatalf("vi fallback = %q", got)
	}
	if got := Localize(vi, "The amount field is required."); got != "Số tiền là bắt buộc." {
		t.Fatalf("vi Localize = %q", got)
	}
	if got := T(WithLocale(context.Background(), "zh-TW"), "demo.hello"); got != "你好！" {
		t.Fatalf("zh-TW T = %q", got)
	}
}

// Every translation must name a key from en.json and keep its {placeholders}:
// a stale key is dead weight, and a dropped placeholder loses the value.
func TestLangFilesMatchEnglish(t *testing.T) {
	t.Parallel()

	names, err := fs.Glob(lang.Files, "*.json")
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string) map[string]string {
		raw, err := fs.ReadFile(lang.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		var texts map[string]string
		if err := json.Unmarshal(raw, &texts); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return texts
	}
	english := read("en.json")
	placeholders := func(s string) string {
		found := regexp.MustCompile(`\{\w+\}`).FindAllString(s, -1)
		slices.Sort(found)
		return strings.Join(slices.Compact(found), " ")
	}
	for _, name := range names {
		if name == "en.json" {
			continue
		}
		for key, text := range read(name) {
			if strings.HasPrefix(key, fieldPrefix) {
				continue
			}
			en, ok := english[key]
			if !ok {
				t.Errorf("%s: %q is not in en.json", name, key)
				continue
			}
			if placeholders(text) != placeholders(en) {
				t.Errorf("%s: %q has placeholders %q, en.json has %q", name, key, placeholders(text), placeholders(en))
			}
		}
	}
}
