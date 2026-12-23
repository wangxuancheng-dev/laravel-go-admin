package feature_test

import (
	"go.laravel.com/lang"
	"testing"

	"app/internal/i18n"
	"app/tests"
)

func TestTextRendersInEachReadersLanguage(t *testing.T) {
	client := tests.New(t)
	en := i18n.WithLocale(client.Context(), i18n.English)
	zh := i18n.WithLocale(client.Context(), i18n.Chinese)

	failed := i18n.Key(":kind on :tenant failed: :detail", "tenant", "acme", "detail", "disk full :tenant").
		With("kind", i18n.Key("Backup"))
	if got := failed.In(en); got != "Backup on acme failed: disk full :tenant" {
		t.Fatalf("en = %q", got)
	}
	if got := failed.In(zh); got != "租户 acme 的备份任务失败：disk full :tenant" {
		t.Fatalf("zh = %q", got)
	}
	if got := failed.String(); got != "Backup on acme failed: disk full :tenant" {
		t.Fatalf("String = %q", got)
	}
	if got := i18n.Literal("Maintenance tonight").In(zh); got != "Maintenance tonight" {
		t.Fatalf("literal = %q", got)
	}
	if got := lang.Get(zh, "The password must be at least :min characters.", "min", "10"); got != "密码至少需要 10 个字符。" {
		t.Fatalf("T fill = %q", got)
	}
	missing := "missing.key" // a variable, so the catalog lint leaves it alone
	if got := lang.Get(zh, missing); got != missing {
		t.Fatalf("missing key = %q", got)
	}
}
