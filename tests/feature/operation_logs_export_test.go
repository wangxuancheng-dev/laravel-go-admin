package feature_test

import (
	"net/url"
	"strings"
	"testing"
)

func TestOperationLogsCSVExport(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Post("/roles", url.Values{
		"name": {"Exporter"},
		"slug": {"exporter"},
	}).AssertRedirect("/roles")

	res := as.Get("/operation-logs/export").AssertOK()
	body := res.Body
	if !strings.Contains(body, "id,method,path,status,user_email,ip,created_at") {
		t.Fatalf("missing CSV header: %s", body)
	}
	if !strings.Contains(body, "POST") || !strings.Contains(body, "/roles") {
		t.Fatalf("missing log row: %s", body)
	}
}
