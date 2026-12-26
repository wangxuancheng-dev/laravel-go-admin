package oplog

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"

	"go.laravel.com/web"
)

func TestNestFormNestsBracketKeys(t *testing.T) {
	got := nestForm(url.Values{
		"user[name]":     {"Ada"},
		"user[password]": {"secret"},
		"role_ids[]":     {"1", "2"},
	})
	user, _ := got["user"].(map[string]any)
	if user["name"] != "Ada" || user["password"] != "secret" {
		t.Fatalf("user = %#v", got["user"])
	}
	ids, _ := got["role_ids"].([]any)
	if len(ids) != 2 || ids[0] != "1" || ids[1] != "2" {
		t.Fatalf("role_ids = %#v", got["role_ids"])
	}
}

func TestCaptureInputRewindsMultipartBody(t *testing.T) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("name", "Ada")
	_ = w.WriteField("password", "secret")
	_ = w.Close()

	req := httptest.NewRequest("POST", "/admin/profile", bytes.NewReader(body.Bytes()))
	req.Header.Set("Content-Type", w.FormDataContentType())
	r := &web.Request{Request: req}

	input := captureInput(r)
	if input["name"] != "Ada" || input["password"] != "secret" {
		t.Fatalf("input = %#v", input)
	}

	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "name") || !strings.Contains(string(raw), "Ada") {
		t.Fatalf("body was not rewound for the handler: %q", raw)
	}
}

func TestCaptureInputStoresUploadFilenameOnly(t *testing.T) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("title", "Report")
	part, err := w.CreateFormFile("file", "big.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(part, strings.Repeat("x", 64<<10)); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()

	req := httptest.NewRequest("POST", "/admin/imports", bytes.NewReader(body.Bytes()))
	req.Header.Set("Content-Type", w.FormDataContentType())
	input := captureInput(&web.Request{Request: req})

	file, _ := input["file"].(map[string]any)
	if file["filename"] != "big.csv" || file["_file"] != true {
		t.Fatalf("file meta = %#v", input["file"])
	}
	encoded, _ := json.Marshal(input)
	if bytes.Contains(encoded, bytes.Repeat([]byte("x"), 100)) {
		t.Fatalf("file contents were logged: %s", encoded)
	}
	if input["title"] != "Report" {
		t.Fatalf("title = %#v", input["title"])
	}
}

func TestRedactNestedBracketPassword(t *testing.T) {
	keys := redactKeys(t.Context())
	nested := nestForm(url.Values{"user[password]": {"secret"}, "user[email]": {"a@b.c"}})
	got := RedactMap(nested, keys)
	user := got["user"].(map[string]any)
	if user["password"] != Redacted {
		t.Fatalf("password = %#v", user["password"])
	}
	if user["email"] != "a@b.c" {
		t.Fatalf("email = %#v", user["email"])
	}
}

func TestFitToBudgetKeepsShortFieldsAndTruncatesLongest(t *testing.T) {
	got := fitToBudget(map[string]any{
		"slug":  "pro",
		"name":  "Acme",
		"notes": strings.Repeat("n", 200),
		"body":  strings.Repeat("b", 500),
	}, 120)

	if got["slug"] != "pro" || got["name"] != "Acme" {
		t.Fatalf("short fields should stay intact: %#v", got)
	}
	if got["notes"] == strings.Repeat("n", 200) && got["body"] == strings.Repeat("b", 500) {
		t.Fatalf("expected long fields to be truncated: %#v", got)
	}
	if got["body"] == strings.Repeat("b", 500) && got["_omitted"] == nil {
		t.Fatalf("longest field should be truncated or omitted: %#v", got)
	}
}

func TestClipFieldDoesNotSplitUTF8(t *testing.T) {
	got := clipField("你好世界", 8)
	if !utf8.ValidString(got) {
		t.Fatalf("invalid utf8: %q", got)
	}
}

func TestTruncateSliceKeepsStructuredItems(t *testing.T) {
	got, ok := truncateSlice([]any{
		map[string]any{"password": Redacted},
		map[string]any{"note": strings.Repeat("n", 200)},
	}, 80).([]any)
	if !ok {
		t.Fatalf("expected slice, got %#v", got)
	}
	first, _ := got[0].(map[string]any)
	if first["password"] != Redacted {
		t.Fatalf("structured item should stay a map: %#v", got)
	}
}

func TestRedactReceivingAccounts(t *testing.T) {
	got := RedactMap(map[string]any{"account_no": "970436", "reference": "Bank 970436"}, redactKeys(t.Context()))
	if got["account_no"] != Redacted || got["reference"] != Redacted {
		t.Fatalf("got = %#v", got)
	}
}
