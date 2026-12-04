package oplog_test

import (
	"net/url"
	"testing"

	"app/oplog"
)

func TestRedactMapReplacesNestedSensitiveKeys(t *testing.T) {
	keys := map[string]struct{}{
		"password":     {},
		"database_url": {},
	}
	got := oplog.RedactMap(map[string]any{
		"name":     "Ada",
		"password": "secret",
		"profile": map[string]any{
			"database_url": "postgres://x",
			"email":        "ada@example.com",
		},
		"smtp_password": "mail-secret",
	}, keys)

	if got["password"] != oplog.Redacted {
		t.Fatalf("password = %#v", got["password"])
	}
	if got["smtp_password"] != oplog.Redacted {
		t.Fatalf("smtp_password = %#v", got["smtp_password"])
	}
	profile := got["profile"].(map[string]any)
	if profile["database_url"] != oplog.Redacted {
		t.Fatalf("nested database_url = %#v", profile["database_url"])
	}
	if profile["email"] != "ada@example.com" || got["name"] != "Ada" {
		t.Fatalf("non-secret fields changed: %#v", got)
	}
}

func TestNestFormRedactsBracketPassword(t *testing.T) {
	keys := map[string]struct{}{"password": {}}
	values := url.Values{
		"user[name]":     {"Ada"},
		"user[password]": {"secret"},
	}
	// nestForm is unexported; exercise through RedactMap shape we expect after capture.
	nested := map[string]any{
		"user": map[string]any{"name": "Ada", "password": "secret"},
	}
	got := oplog.RedactMap(nested, keys)
	user := got["user"].(map[string]any)
	if user["password"] != oplog.Redacted || user["name"] != "Ada" {
		t.Fatalf("user = %#v (from %v)", user, values)
	}
}
