package feature_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/schedule"
	"go.laravel.com/webtest"

	"app/actions"
	"app/commands"
	"app/models"
)

const scheduledTasksURL = platformURL + "/platform/scheduled-tasks"

func TestScheduleRegistersEveryTask(t *testing.T) {
	s := schedule.New(schedule.Config{})
	commands.Schedule(t.Context(), s)

	if err := s.Check(); err != nil {
		t.Fatal(err)
	}
	if got, want := len(s.Tasks()), len(commands.Tasks()); got != want {
		t.Fatalf("scheduled %d tasks, registry has %d", got, want)
	}
	if _, ok := commands.TaskByName("backup-tenants"); !ok {
		t.Fatal("backup-tenants is not in the registry")
	}
	if _, ok := commands.TaskByName("nope"); ok {
		t.Fatal("found a task that does not exist")
	}
}

func TestScheduledTasksListLastRun(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	first := commands.Tasks()[0]
	message := "disk full"
	output := "pruned 3 rows"
	run := models.ScheduledTaskRun{
		TaskName: first.Name, StartedAt: time.Now().Add(-time.Minute), FinishedAt: time.Now(),
		DurationMs: 60000, Success: false, Error: &message, Output: &output, Trigger: models.TaskTriggerCron,
	}
	if err := model.Create(client.Context(), &run); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Get(scheduledTasksURL).AssertOK().
		AssertInertia("platform/scheduled-tasks/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("tasks", len(commands.Tasks()))
			props.Equals("tasks.0.name", first.Name)
			props.Equals("tasks.0.expression", first.Expression)
			props.Equals("tasks.0.description", first.Description)
			props.Equals("tasks.0.last_run.error", message)
			props.Equals("tasks.0.last_run.output", output)
			props.Equals("tasks.0.last_run.trigger", models.TaskTriggerCron)
			props.Equals("tasks.0.last_run.success", false)
		})
}

func TestSchedulerRunsAreRecorded(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn)
	ctx := client.Context()
	def, ok := commands.TaskByName("prune-security-logs")
	if !ok {
		t.Fatal("prune-security-logs missing")
	}

	if err := commands.RunTask(ctx, def, models.TaskTriggerCron, nil); err != nil {
		t.Fatal(err)
	}
	failing := def
	failing.Run = func(context.Context) error { return errors.New("queue is down") }
	if err := commands.RunTask(ctx, failing, models.TaskTriggerCron, nil); err == nil {
		t.Fatal("expected failing task error")
	}

	runs, err := model.Query[models.ScheduledTaskRun]().Where("task_name", "=", def.Name).OrderBy("id").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("recorded %d runs, want 2", len(runs))
	}
	if !runs[0].Success || runs[0].Error != nil || runs[0].Trigger != models.TaskTriggerCron {
		t.Fatalf("unexpected successful run: %+v", runs[0])
	}
	if runs[0].Output == nil || !strings.Contains(*runs[0].Output, "queued prune-security-logs") {
		t.Fatalf("expected run output, got %+v", runs[0].Output)
	}
	if runs[1].Success || runs[1].Error == nil || *runs[1].Error != "queue is down" {
		t.Fatalf("unexpected failed run: %+v", runs[1])
	}
}

func TestOldScheduledTaskRunsAreDropped(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn)
	ctx := client.Context()
	old := models.ScheduledTaskRun{
		TaskName: "purge-media-trash", StartedAt: time.Now().AddDate(0, -6, 0), FinishedAt: time.Now().AddDate(0, -6, 0),
		Success: true, Trigger: models.TaskTriggerCron,
	}
	if err := model.Create(ctx, &old); err != nil {
		t.Fatal(err)
	}

	if err := actions.RecordScheduledTaskRun(ctx, "purge-media-trash", time.Now(), time.Now(), nil, models.TaskTriggerCron, nil, actions.ScheduledTaskRunKeep("Daily"), ""); err != nil {
		t.Fatal(err)
	}

	runs, err := model.Query[models.ScheduledTaskRun]().Where("task_name", "=", "purge-media-trash").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].ID == old.ID {
		t.Fatalf("expected only the new run, got %+v", runs)
	}
}

func TestScheduledTaskRunOutputIsTruncated(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn)
	ctx := client.Context()
	long := strings.Repeat("x", 9000)
	if err := actions.RecordScheduledTaskRun(ctx, "prune-orphan-media", time.Now(), time.Now(), nil, models.TaskTriggerCron, nil, actions.ScheduledTaskRunKeep("Daily"), long); err != nil {
		t.Fatal(err)
	}
	run, err := model.Query[models.ScheduledTaskRun]().Where("task_name", "=", "prune-orphan-media").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if run.Output == nil || len(*run.Output) > 8000 || !strings.HasSuffix(*run.Output, "… (truncated)") {
		t.Fatalf("expected truncated output, got len=%d value=%q", len(ptrStr(run.Output)), ptrStr(run.Output))
	}
}

func ptrStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func TestFrequentScheduledTaskRunsKeepLessHistory(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn)
	ctx := client.Context()
	name := "demo-every-minute"
	stale := models.ScheduledTaskRun{
		TaskName: name, StartedAt: time.Now().AddDate(0, 0, -10), FinishedAt: time.Now().AddDate(0, 0, -10),
		Success: true, Trigger: models.TaskTriggerCron,
	}
	recent := models.ScheduledTaskRun{
		TaskName: name, StartedAt: time.Now().AddDate(0, 0, -3), FinishedAt: time.Now().AddDate(0, 0, -3),
		Success: true, Trigger: models.TaskTriggerCron,
	}
	for _, run := range []*models.ScheduledTaskRun{&stale, &recent} {
		if err := model.Create(ctx, run); err != nil {
			t.Fatal(err)
		}
	}

	keep := actions.ScheduledTaskRunKeep("Every minute")
	if keep != 7*24*time.Hour {
		t.Fatalf("minute keep = %v, want 7 days", keep)
	}
	if got := actions.ScheduledTaskRunKeep("Every second"); got != 24*time.Hour {
		t.Fatalf("second keep = %v, want 1 day", got)
	}

	if err := actions.RecordScheduledTaskRun(ctx, name, time.Now(), time.Now(), nil, models.TaskTriggerCron, nil, keep, ""); err != nil {
		t.Fatal(err)
	}

	runs, err := model.Query[models.ScheduledTaskRun]().Where("task_name", "=", name).OrderBy("id").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].ID != recent.ID {
		t.Fatalf("expected recent run kept and stale dropped, got %+v", runs)
	}
}

func TestOperatorRunsAScheduledTaskByHand(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	as := client.ActingAs(&admin).From(scheduledTasksURL)

	as.Post(scheduledTasksURL+"/prune-security-logs/run", url.Values{}).
		AssertRedirect(scheduledTasksURL).
		AssertFlash("status", "Task finished.")

	run, err := model.Query[models.ScheduledTaskRun]().Where("task_name", "=", "prune-security-logs").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !run.Success || run.Trigger != models.TaskTriggerManual || run.OperatorID == nil || *run.OperatorID != admin.ID {
		t.Fatalf("unexpected manual run: %+v", run)
	}
	if run.Output == nil || !strings.Contains(*run.Output, "queued prune-security-logs") {
		t.Fatalf("expected manual run output, got %+v", run.Output)
	}

	as.Post(scheduledTasksURL+"/no-such-task/run", url.Values{}).AssertNotFound()
}

func TestScheduledTaskRunHistory(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	ctx := client.Context()
	name := "prune-security-logs"
	output := "queued prune-security-logs for 1 tenants"
	older := models.ScheduledTaskRun{
		TaskName: name, StartedAt: time.Now().Add(-2 * time.Minute), FinishedAt: time.Now().Add(-2 * time.Minute),
		DurationMs: 10, Success: true, Output: &output, Trigger: models.TaskTriggerCron,
	}
	newer := models.ScheduledTaskRun{
		TaskName: name, StartedAt: time.Now().Add(-time.Minute), FinishedAt: time.Now().Add(-time.Minute),
		DurationMs: 20, Success: false, Trigger: models.TaskTriggerManual, OperatorID: &admin.ID,
	}
	other := models.ScheduledTaskRun{
		TaskName: "purge-media-trash", StartedAt: time.Now(), FinishedAt: time.Now(),
		Success: true, Trigger: models.TaskTriggerCron,
	}
	for _, run := range []*models.ScheduledTaskRun{&older, &newer, &other} {
		if err := model.Create(ctx, run); err != nil {
			t.Fatal(err)
		}
	}

	as := client.ActingAs(&admin)
	as.Get(scheduledTasksURL + "/" + name).AssertOK().
		AssertInertia("platform/scheduled-tasks/Show").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("task.name", name)
			props.Equals("task.expression", "Daily")
			props.Equals("task.description", "Deletes old security logs on the platform and queues the same prune for each tenant.")
			props.Count("runs.data", 2)
			props.Equals("runs.data.0.id", newer.ID)
			props.Equals("runs.data.0.success", false)
			props.Equals("runs.data.0.trigger", models.TaskTriggerManual)
			props.Equals("runs.data.0.operator_name", admin.Name)
			props.Equals("runs.data.1.id", older.ID)
			props.Equals("runs.data.1.success", true)
			props.Equals("runs.data.1.output", output)
			props.Equals("runs.data.1.operator_name", nil)
		})

	as.Get(scheduledTasksURL + "/" + name + "?success=1").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("runs.data", 1)
			props.Equals("runs.data.0.id", older.ID)
			props.Equals("success", "1")
		})

	as.Get(scheduledTasksURL + "/no-such-task").AssertNotFound()
}

func TestPlatformViewerCanListButNotRunScheduledTasks(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn)
	viewer, err := model.Query[models.Role]().Where("slug", "=", "viewer").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	user, err := actions.CreateUser(client.Context(), actions.UserInput{
		Name: "Viewer", Email: "viewer@example.com", Password: "Password123", RoleIDs: []int64{viewer.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	as := client.ActingAs(&user)
	as.Get(scheduledTasksURL).AssertOK().AssertInertia("platform/scheduled-tasks/Index")
	as.Get(scheduledTasksURL + "/prune-security-logs").AssertOK().AssertInertia("platform/scheduled-tasks/Show")
	as.Post(scheduledTasksURL+"/prune-security-logs/run", url.Values{}).AssertForbidden()
	client.AssertDatabaseCount("scheduled_task_runs", 0)
}
