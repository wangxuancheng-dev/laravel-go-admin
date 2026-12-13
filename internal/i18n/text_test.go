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

func TestPlainTextFromBeforeJSONScansAsLiteral(t *testing.T) {
	t.Parallel()

	var text Text
	if err := text.Scan("Backup finished."); err != nil || text.Literal != "Backup finished." || text.Key != "" {
		t.Fatalf("text = %+v, %v", text, err)
	}
	var lines Lines
	if err := lines.Scan([]byte("ran one\nran two")); err != nil || lines.In(Chinese) != "ran one\nran two" {
		t.Fatalf("lines = %+v, %v", lines, err)
	}
	var empty Lines
	stored, _ := Lines(nil).Value()
	if err := empty.Scan(stored); err != nil || empty != nil {
		t.Fatalf("empty lines = %+v, %v", empty, err)
	}
}
