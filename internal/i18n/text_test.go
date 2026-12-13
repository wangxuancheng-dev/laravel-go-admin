package i18n

import "testing"

func TestTextRendersInEachReadersLanguage(t *testing.T) {
	t.Parallel()

	failed := Key("ops.tenant_task_failed", "tenant", "acme", "detail", "disk full {tenant}").
		With("kind", Key("operation.backup"))
	if got := failed.In(English); got != "Backup on acme failed: disk full {tenant}" {
		t.Fatalf("en = %q", got)
	}
	if got := failed.In(Chinese); got != "租户 acme 的备份任务失败：disk full {tenant}" {
		t.Fatalf("zh = %q", got)
	}
	if got := Literal("Maintenance tonight").In(Chinese); got != "Maintenance tonight" {
		t.Fatalf("literal = %q", got)
	}
}

func TestTextRoundTripsThroughTheDatabase(t *testing.T) {
	t.Parallel()

	want := Key("notify.import_finished_body", "ok", "3", "failed", "1")
	stored, err := want.Value()
	if err != nil {
		t.Fatal(err)
	}
	var got Text
	if err := got.Scan([]byte(stored.(string))); err != nil {
		t.Fatal(err)
	}
	if got.In(Chinese) != want.In(Chinese) || got.String() != "Imported 3 users (1 failed)." {
		t.Fatalf("scanned %+v", got)
	}
}
