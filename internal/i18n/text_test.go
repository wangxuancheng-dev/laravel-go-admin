package i18n

import "testing"

func TestTextRoundTripsThroughTheDatabase(t *testing.T) {
	t.Parallel()

	want := Key("Imported :ok users (:failed failed).", "ok", "3", "failed", "1")
	stored, err := want.Value()
	if err != nil {
		t.Fatal(err)
	}
	var got Text
	if err := got.Scan([]byte(stored.(string))); err != nil {
		t.Fatal(err)
	}
	if got.Key != want.Key || got.String() != "Imported 3 users (1 failed)." {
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
	if err := lines.Scan([]byte("ran one\nran two")); err != nil || len(lines) != 2 || lines[1].String() != "ran two" {
		t.Fatalf("lines = %+v, %v", lines, err)
	}
	var empty Lines
	stored, _ := Lines(nil).Value()
	if err := empty.Scan(stored); err != nil || empty != nil {
		t.Fatalf("empty lines = %+v, %v", empty, err)
	}
}
