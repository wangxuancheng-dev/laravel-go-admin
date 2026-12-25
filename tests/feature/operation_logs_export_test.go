package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"app/internal/tenancy"
	"app/jobs"
	"app/models"
	"app/oplog"
)

func TestOperationLogsCSVExport(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)
	as.Post("/admin/roles", url.Values{
		"name": {"Exporter"},
		"slug": {"exporter"},
	}).AssertRedirect("/admin/roles")

	res := as.Get("/admin/operation-logs/export").AssertOK()
	body := res.Body
	if !strings.Contains(body, "id,method,path,status,user_email,ip,created_at,changes") {
		t.Fatalf("missing CSV header: %s", body)
	}
	if !strings.Contains(body, "POST") || !strings.Contains(body, "/admin/roles") {
		t.Fatalf("missing log row: %s", body)
	}
}

func TestQueuedOperationLogsExportRespectsDayFilter(t *testing.T) {
	t.Parallel()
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
		Filter:   oplog.Filter{From: "2024-06-15", To: "2024-06-15", Tz: "UTC"},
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

func TestQueuedExportsStopAtTheRowLimitAndSaySo(t *testing.T) {
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	defer jobs.SetExportLimitForTest(5, 2)()
	export := func() models.Export {
		t.Helper()
		exp := models.Export{UserID: admin.ID, Kind: models.ExportKindOperationLogs, Status: models.ExportQueued}
		if err := model.Create(ctx, &exp); err != nil {
			t.Fatal(err)
		}
		queuetest.Attempt(t, ctx, jobs.ExportOperationLogs{ExportID: exp.ID}).AssertSucceeded()
		done, err := model.Query[models.Export]().Find(ctx, exp.ID)
		if err != nil {
			t.Fatal(err)
		}
		return done
	}
	logs := func(n int) {
		t.Helper()
		for i := range n {
			if err := model.Create(ctx, &models.OperationLog{Method: "GET", Path: fmt.Sprintf("/page-%d", i), Status: 200}); err != nil {
				t.Fatal(err)
			}
		}
	}
	count := func() int {
		n, err := model.Query[models.OperationLog]().Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	logs(5 - count())
	if exact := export(); exact.Rows != 5 || exact.Truncated {
		t.Fatalf("exactly the limit: rows=%d truncated=%v", exact.Rows, exact.Truncated)
	}

	logs(3)
	over := export()
	if over.Rows != 5 || !over.Truncated {
		t.Fatalf("over the limit: rows=%d truncated=%v", over.Rows, over.Truncated)
	}
	data, err := storage.Use("local").Get(ctx, tenancy.FilePath(ctx, "exports/"+*over.Path))
	if err != nil {
		t.Fatal(err)
	}
	// The header and the five newest rows, across several batches.
	if lines := strings.Split(strings.TrimSpace(string(data)), "\n"); len(lines) != 6 || !strings.Contains(lines[1], "/page-2") {
		t.Fatalf("csv:\n%s", data)
	}
}

func TestOperationLogsDateRangeAndFieldFilters(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	ipKeep := "203.0.113.10"
	ipDrop := "198.51.100.9"

	keep := models.OperationLog{Method: "POST", Path: "/admin/roles", Status: 201, IP: &ipKeep}
	outside := models.OperationLog{Method: "POST", Path: "/admin/roles", Status: 201, IP: &ipKeep}
	wrongMethod := models.OperationLog{Method: "GET", Path: "/admin/roles", Status: 200, IP: &ipKeep}
	wrongIP := models.OperationLog{Method: "POST", Path: "/admin/roles", Status: 201, IP: &ipDrop}
	for _, row := range []*models.OperationLog{&keep, &outside, &wrongMethod, &wrongIP} {
		if err := model.Create(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	inRange := time.Date(2024, 6, 16, 10, 0, 0, 0, time.UTC)
	outRange := time.Date(2024, 6, 10, 10, 0, 0, 0, time.UTC)
	for id, at := range map[int64]time.Time{
		keep.ID:        inRange,
		outside.ID:     outRange,
		wrongMethod.ID: inRange,
		wrongIP.ID:     inRange,
	} {
		if _, err := db.Exec(ctx, "UPDATE operation_logs SET created_at = ? WHERE id = ?", at, id); err != nil {
			t.Fatal(err)
		}
	}

	as := client.ActingAs(&admin)
	as.Get("/admin/operation-logs?from=2024-06-16T09:00&to=2024-06-16T11:00&method=POST&path=/admin/roles&ip=203.0.113&status=201&tz=UTC").
		AssertOK().
		AssertInertia("admin/logs/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("from", "2024-06-16T09:00").
				Equals("to", "2024-06-16T11:00").
				Equals("method", "POST").
				Equals("path", "/admin/roles").
				Equals("ip", "203.0.113").
				Equals("status", "201")
			props.Has("logs.data").Count("logs.data", 1).
				First("logs.data", func(row *webtest.JSON) {
					row.Equals("path", "/admin/roles").Equals("method", "POST").Equals("status", float64(201)).Etc()
				})
		})

	csv := as.Get("/admin/operation-logs/export?from=2024-06-16T09:00&to=2024-06-16T11:00&method=POST&ip=203.0.113&status=201&tz=UTC").
		AssertOK().Body
	if !strings.Contains(csv, "/admin/roles") || strings.Contains(csv, "198.51.100.9") {
		t.Fatalf("unexpected CSV: %s", csv)
	}
	as.Get("/admin/operation-logs?from=2024-06-18T12:00&to=2024-06-15T12:00&tz=UTC").AssertInvalid("from")
}

func TestQueuedOperationLogsExportRespectsDateRange(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()

	keep := models.OperationLog{Method: "DELETE", Path: "/keep-range", Status: 204}
	drop := models.OperationLog{Method: "DELETE", Path: "/drop-range", Status: 204}
	if err := model.Create(ctx, &keep); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &drop); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "UPDATE operation_logs SET created_at = ? WHERE id = ?", time.Date(2024, 7, 2, 8, 0, 0, 0, time.UTC), keep.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "UPDATE operation_logs SET created_at = ? WHERE id = ?", time.Date(2024, 7, 10, 8, 0, 0, 0, time.UTC), drop.ID); err != nil {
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
		Filter: oplog.Filter{
			From: "2024-07-02T07:00", To: "2024-07-02T09:00", Tz: "UTC",
			Method: "DELETE", Path: "keep-range",
		},
	}).AssertSucceeded()

	updated, err := model.Query[models.Export]().Find(ctx, exp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Rows != 1 {
		t.Fatalf("rows=%d want 1 error=%v", updated.Rows, updated.Error)
	}
	data, err := storage.Use("local").Get(ctx, tenancy.FilePath(ctx, "exports/"+*updated.Path))
	if err != nil {
		t.Fatal(err)
	}
	csv := string(data)
	if !strings.Contains(csv, "/keep-range") || strings.Contains(csv, "/drop-range") {
		t.Fatalf("unexpected CSV: %s", csv)
	}
}

func TestSecurityLogExportNeedsSecurityPermission(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	auditor := userWith(t, client, "auditor@example.com", "logs.view")

	client.ActingAs(&auditor).Post("/admin/security-logs/exports", nil).AssertForbidden()
	client.ActingAs(&admin).Post("/admin/security-logs/exports", nil).AssertRedirect("/admin/exports")
}

func TestQueuedExportsKeepTheListFilter(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	queued := queuetest.New(client, queuetest.Only(jobs.ExportOperationLogs{}, jobs.ExportSecurityLogs{}))
	as := client.ActingAs(&admin)

	as.Post("/admin/operation-logs/exports?method=DELETE&path=keep&from=2024-07-02&tz=Asia/Shanghai", nil).AssertRedirect("/admin/exports")
	queued.AssertPushed(func(job queuetest.Job[jobs.ExportOperationLogs]) bool {
		f := job.Job.Filter
		return f.Method == "DELETE" && f.Path == "keep" && f.From == "2024-07-02" && f.Tz == "Asia/Shanghai"
	})

	as.Post("/admin/security-logs/exports?event=login.failed&ip=10.0.0.1", nil).AssertRedirect("/admin/exports")
	queued.AssertPushed(func(job queuetest.Job[jobs.ExportSecurityLogs]) bool {
		return job.Job.Filter.Event == "login.failed" && job.Job.Filter.IP == "10.0.0.1"
	})
}

func TestSecurityLogExportNeutralisesFormulas(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	client.WithHeader("User-Agent", `=HYPERLINK("http://evil.test")`).
		Post("/login", url.Values{"email": {"admin@example.com"}, "password": {"wrong"}})

	res := client.ActingAs(&admin).Get("/admin/security-logs/export").AssertOK()
	if !strings.Contains(res.Body, `"'=HYPERLINK(""http://evil.test"")"`) {
		t.Fatalf("formula cell not neutralised:\n%s", res.Body)
	}
}
