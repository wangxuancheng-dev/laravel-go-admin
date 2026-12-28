package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/actions/servers"
	"app/internal/i18n"
	"app/models"
)

// monitored has the monitor on, a queue that needs workers, and mail faked.
func monitored(t *testing.T) (*laraveltest.Client, models.User, *mailtest.Fake) {
	t.Helper()
	client, admin := seeded(t, "admin@example.com", tenancyOn,
		laraveltest.Env(map[string]string{"QUEUE_CONNECTION": "database"}))
	emails := mailtest.New(client)
	client.ActingAs(&admin).Put(platformURL+"/platform/ops/servers", url.Values{"enabled": {"1"}}).
		AssertRedirect("/platform/ops?tab=servers")
	return client, admin, emails
}

func report(t *testing.T, client *laraveltest.Client, role string, queues ...string) {
	t.Helper()
	if err := servers.Report(client.Context(), role, queues); err != nil {
		t.Fatal(err)
	}
}

func reportAll(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	report(t, client, models.ServerWeb)
	report(t, client, models.ServerWorker, "fast", "tenant", "slow", "default")
	report(t, client, models.ServerScheduler)
}

func checkServers(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	// The disk and memory of the machine running the tests are none of their business.
	if _, err := db.Table("server_processes").Update(client.Context(), db.Values{"disk_used": 1, "disk_total": 100, "memory_used": 1, "memory_total": 100}); err != nil {
		t.Fatal(err)
	}
	if err := client.Tick("server-check"); err != nil {
		t.Fatal(err)
	}
}

func serverNotices(t *testing.T, client *laraveltest.Client, admin models.User) []string {
	t.Helper()
	rows, err := model.Query[models.Notification]().Where("user_id", "=", admin.ID).
		Where("type", "=", models.NotifyServerProblem).OrderBy("id").Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	notices := make([]string, len(rows))
	for i, row := range rows {
		notices[i] = row.Title.String() + ": " + row.Body.String()
	}
	return notices
}

func TestServersReportOnlyWhileTheMonitorIsOn(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)

	if err := client.Tick("server-report"); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseCount("server_processes", 0)

	as := client.ActingAs(&admin)
	as.Put(platformURL+"/platform/ops/servers", url.Values{"enabled": {"1"}}).AssertRedirect("/platform/ops?tab=servers")
	for range 2 {
		if err := client.Tick("server-report"); err != nil {
			t.Fatal(err)
		}
	}
	as.Get(platformURL + "/platform/ops?tab=servers").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("servers.enabled", true).Count("servers.processes", 1).
			Equals("servers.processes.0.role", "web").Equals("servers.processes.0.online", true).Etc()
	})

	if err := client.Tick("server-leave"); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseCount("server_processes", 0)

	report(t, client, models.ServerWeb)
	as.Put(platformURL+"/platform/ops/servers", url.Values{"enabled": {"0"}}).AssertRedirect("/platform/ops?tab=servers")
	client.AssertDatabaseCount("server_processes", 0)
}

func TestServerMonitorNeedsManage(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn)
	viewer := userWith(t, client, "ops-viewer@example.com", "platform.tenants.view")

	client.ActingAs(&viewer).Put(platformURL+"/platform/ops/servers", url.Values{"enabled": {"1"}}).AssertForbidden()
}

func TestOperatorsHearOnceThatAWorkerStoppedAndOnceThatItIsBack(t *testing.T) {
	t.Parallel()
	client, admin, emails := monitored(t)
	reportAll(t, client)
	checkServers(t, client)
	client.AssertDatabaseCount("server_alerts", 0)

	alive := func(d time.Duration) {
		client.Travel(d)
		report(t, client, models.ServerWeb)
		report(t, client, models.ServerScheduler)
		checkServers(t, client)
	}
	alive(2 * time.Minute)
	if got := serverNotices(t, client, admin); len(got) != 0 {
		t.Fatalf("notified before the problem lasted: %v", got)
	}
	shown := func(count int) {
		t.Helper()
		client.ActingAs(&admin).Get(platformURL + "/platform/ops?tab=servers").AssertOK().
			AssertInertiaMatches(func(props *webtest.JSON) { props.Count("servers.alerts", count).Etc() })
	}
	shown(0)
	alive(2 * time.Minute)
	alive(2 * time.Minute)
	got := serverNotices(t, client, admin)
	if len(got) != 2 || !strings.Contains(strings.Join(got, "\n"), "(fast,tenant,slow,default) stopped reporting") ||
		!strings.Contains(strings.Join(got, "\n"), "No worker takes jobs from these queues: default, fast, tenant, slow") {
		t.Fatalf("notices = %v, want the worker and its queues once each", got)
	}
	shown(2)
	mails := emails.QueuedEmails()
	if len(mails) == 0 || mails[0].Connection != "sync" {
		t.Fatalf("mails = %+v, want them sent without a worker", mails)
	}
	if link := platformURL + "/platform/ops?tab=servers"; !strings.Contains(mails[0].Email.HTML, link) {
		t.Fatalf("mail doesn't link to %s: %s", link, mails[0].Email.HTML)
	}

	reportAll(t, client)
	checkServers(t, client)
	checkServers(t, client)
	got = serverNotices(t, client, admin)
	if len(got) != 4 || !strings.HasPrefix(got[2], "Server problem resolved: ") {
		t.Fatalf("notices = %v, want one more per problem", got)
	}
	client.AssertDatabaseCount("server_alerts", 0)
}

func TestARetiredServerIsForgottenWithoutARecoveryNotice(t *testing.T) {
	t.Parallel()
	client, admin, _ := monitored(t)
	reportAll(t, client)
	// Another web server that stops for good.
	now := date.Now(client.Context())
	if err := db.Table("server_processes").Insert(client.Context(), db.Values{
		"identity": "old", "instance": "old", "host": "web-2", "role": models.ServerWeb, "queues": "", "version": "",
		"started_at": now, "seen_at": now, "cpu_percent": 0, "memory_used": 0, "memory_total": 0,
		"disk_used": 0, "disk_total": 0, "db_in_use": 0, "db_max": 0,
	}); err != nil {
		t.Fatal(err)
	}
	for _, d := range []time.Duration{2 * time.Minute, 2 * time.Minute, 24 * time.Hour} {
		client.Travel(d)
		reportAll(t, client)
		checkServers(t, client)
	}

	got := serverNotices(t, client, admin)
	if len(got) != 1 || got[0] != "Server problem: The web process on server web-2 stopped reporting" {
		t.Fatalf("notices = %v", got)
	}
	client.AssertDatabaseCount("server_alerts", 0)
	client.AssertDatabaseCount("server_processes", 3)
}

func TestBacklogFullDiskAndFullMemoryAreProblems(t *testing.T) {
	t.Parallel()
	client, _, _ := monitored(t)
	reportAll(t, client)
	ctx := client.Context()
	if _, err := db.Table("server_processes").Update(ctx, db.Values{"disk_used": 95, "disk_total": 100, "memory_used": 92, "memory_total": 100}); err != nil {
		t.Fatal(err)
	}
	now := date.Now(ctx)
	for range 101 {
		if err := db.Table("jobs").Insert(ctx, db.Values{"queue": "slow", "payload": "{}", "attempts": 0, "available_at": now, "created_at": now}); err != nil {
			t.Fatal(err)
		}
	}
	if err := client.Tick("server-check"); err != nil {
		t.Fatal(err)
	}

	alerts, err := servers.Alerts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, alert := range alerts {
		texts = append(texts, alert.Problem.String())
	}
	all := strings.Join(texts, "\n")
	if len(alerts) != 3 || !strings.Contains(all, "uses 92% of its memory") || !strings.Contains(all, "is 95% full") || !strings.Contains(all, "Jobs are piling up: slow (101)") {
		t.Fatalf("alerts = %v", texts)
	}
}

func TestAProblemNobodyCanSeeAnymoreIsNotCalledResolved(t *testing.T) {
	t.Parallel()
	client, admin, _ := monitored(t)
	ctx := client.Context()
	reportAll(t, client)
	now := date.Now(ctx)
	// The full server goes down, the worker stops, then the queue itself.
	if _, err := db.Table("server_processes").WhereEq("role", models.ServerWorker).
		Update(ctx, db.Values{"host": "full", "seen_at": now.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	for key, problem := range map[string]string{"disk:full": "disk", "memory:full": "memory", "workers": "workers", "backlog": "backlog"} {
		if err := db.Table("server_alerts").Insert(ctx, db.Values{
			"key": key, "problem": i18n.Literal(problem), "started_at": now, "notified_at": now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(ctx, "drop table jobs"); err != nil {
		t.Fatal(err)
	}
	checkServers(t, client)

	if got := serverNotices(t, client, admin); len(got) != 0 {
		t.Fatalf("notices = %v, want none", got)
	}
	client.AssertDatabaseMissing("server_alerts", db.Values{"key": "disk:full"})
	client.AssertDatabaseHas("server_alerts", db.Values{"key": "workers"})
	client.AssertDatabaseHas("server_alerts", db.Values{"key": "backlog"})
	client.AssertDatabaseHas("server_alerts", db.Values{"key": "queue"})
}

func TestAProblemIsToldAsItIsNow(t *testing.T) {
	t.Parallel()
	client, admin, _ := monitored(t)
	report(t, client, models.ServerWeb)
	report(t, client, models.ServerScheduler)
	checkServers(t, client) // the worker is yet to report
	for range 2 {
		client.Travel(time.Minute)
		report(t, client, models.ServerWeb)
		report(t, client, models.ServerScheduler)
		report(t, client, models.ServerWorker, "slow", "default")
		checkServers(t, client)
	}
	got := serverNotices(t, client, admin)
	if len(got) != 1 || !strings.HasSuffix(got[0], "from these queues: fast, tenant") {
		t.Fatalf("notices = %v, want only the queues without a worker now", got)
	}
}
