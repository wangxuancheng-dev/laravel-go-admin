package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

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

func TestValidationNamesFieldsInTheReadersLanguage(t *testing.T) {
	zh := i18n.WithLocale(tests.New(t).Context(), i18n.Chinese)
	var form struct {
		AccountName string   `json:"account_name"`
		Tags        []string `json:"tags"`
	}
	form.Tags = []string{"ok", ""}
	errs, err := validation.Validate(zh, &form,
		rule.Field(&form.AccountName, rule.Required),
		rule.Field(&form.Tags, rule.Each(rule.Required).Label("tag #:position")),
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(errs.Messages("account_name"), ""); !strings.Contains(got, "户名") {
		t.Fatalf("account_name = %q", got)
	}
	if got := strings.Join(errs.Messages("tags.1"), ""); !strings.Contains(got, "第 2 个标签") {
		t.Fatalf("tags.1 = %q", got)
	}
}
