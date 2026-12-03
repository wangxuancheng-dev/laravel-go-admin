package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/storage"

	"app/internal/tenancy"
	"app/jobs"
	"app/models"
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

func TestQueuedOperationLogsExportRespectsDayFilter(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()

	keep := models.OperationLog{Method: "GET", Path: "/keep", Status: 200}
	drop := models.OperationLog{Method: "GET", Path: "/drop", Status: 200}
	if err := model.Create(ctx, &keep); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &drop); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2024, 6, 15, 12, 0, 0, 0, time.UTC)
	if _, err := db.Exec(ctx, "UPDATE operation_logs SET created_at = ? WHERE id = ?", day, keep.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "UPDATE operation_logs SET created_at = ? WHERE id = ?", day.AddDate(0, 0, -2), drop.ID); err != nil {
		t.Fatal(err)
	}

	exp := models.Export{
		UserID: admin.ID,
		Kind:   models.ExportKindOperationLogs,
		Status: models.ExportQueued,
	}
	if err := model.Create(ctx, &exp); err != nil {
		t.Fatal(err)
	}

	queuetest.Attempt(t, ctx, jobs.ExportOperationLogs{
		ExportID: exp.ID,
		Day:      "2024-06-15",
		Tz:       "UTC",
	}).AssertSucceeded()

	updated, err := model.Query[models.Export]().Find(ctx, exp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != models.ExportReady {
		t.Fatalf("status=%s error=%v", updated.Status, updated.Error)
	}
	if updated.Rows != 1 {
		t.Fatalf("rows=%d want 1", updated.Rows)
	}
	if updated.Path == nil {
		t.Fatal("missing path")
	}

	data, err := storage.Use("local").Get(ctx, tenancy.FilePath(ctx, "exports/"+*updated.Path))
	if err != nil {
		t.Fatal(err)
	}
	csv := string(data)
	if !strings.Contains(csv, "/keep") {
		t.Fatalf("missing filtered row: %s", csv)
	}
	if strings.Contains(csv, "/drop") {
		t.Fatalf("included out-of-range row: %s", csv)
	}
}
