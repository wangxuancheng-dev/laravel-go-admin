package i18n

import (
	"context"
	"testing"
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

func TestMissingTranslationFallsBackToEnglish(t *testing.T) {
	t.Parallel()

	key := "test.fallback_only_en"
	messages[key] = entry{En: "English only."}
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
		"": "zh", "ZH": "zh", "zh-CN": "zh", "en": "en", "en-US": "en", "fr": "zh",
	}
	for raw, want := range cases {
		if got := Parse(raw); got != want {
			t.Fatalf("Parse(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestEntryRest(t *testing.T) {
	t.Parallel()

	const ja Locale = "ja"
	key := "test.rest_ja"
	messages[key] = entry{
		En:   "Hello.",
		Rest: map[Locale]string{ja: "こんにちは。"},
	}
	byEnglish["Hello."] = key
	t.Cleanup(func() {
		delete(messages, key)
		delete(byEnglish, "Hello.")
	})

	// ja is not in supported yet; put it on ctx directly (Parse would fall back).
	ctx := context.WithValue(context.Background(), contextKey{}, ja)
	if got := T(ctx, key); got != "こんにちは。" {
		t.Fatalf("Rest T = %q", got)
	}
	if got := Localize(ctx, "Hello."); got != "こんにちは。" {
		t.Fatalf("Rest Localize = %q", got)
	}
}
