package feature_test

import (
	"errors"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/schedule"
	"go.laravel.com/webtest"

	"app/actions"
	"app/commands"
	"app/listeners"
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
	run := models.ScheduledTaskRun{
		TaskName: first.Name, StartedAt: time.Now().Add(-time.Minute), FinishedAt: time.Now(),
		DurationMs: 60000, Success: false, Error: &message, Trigger: models.TaskTriggerCron,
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
			props.Equals("tasks.0.last_run.error", message)
			props.Equals("tasks.0.last_run.trigger", models.TaskTriggerCron)
			props.Equals("tasks.0.last_run.success", false)
		})
}

func TestSchedulerRunsAreRecorded(t *testing.T) {
	client, _ := seeded(t, "admin@example.com", tenancyOn)
	ctx := client.Context()
	task := schedule.TaskInfo{Name: "prune-security-logs"}

	if err := listeners.RecordScheduledTask(ctx, schedule.TaskFinished{Result: schedule.Result{Task: task, Duration: time.Second}}); err != nil {
		t.Fatal(err)
	}
	failure := schedule.Result{Task: task, Err: errors.New("queue is down"), ExitCode: -1}
	if err := listeners.RecordScheduledTask(ctx, schedule.TaskFinished{Result: failure}); err != nil {
		t.Fatal(err)
	}

	runs, err := model.Query[models.ScheduledTaskRun]().Where("task_name", "=", task.Name).OrderBy("id").Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("recorded %d runs, want 2", len(runs))
	}
	if !runs[0].Success || runs[0].Error != nil || runs[0].Trigger != models.TaskTriggerCron || runs[0].DurationMs != 1000 {
		t.Fatalf("unexpected successful run: %+v", runs[0])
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

	if err := actions.RecordScheduledTaskRun(ctx, "purge-media-trash", time.Now(), time.Now(), nil, models.TaskTriggerCron, nil, actions.ScheduledTaskRunKeep("Daily")); err != nil {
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

	if err := actions.RecordScheduledTaskRun(ctx, name, time.Now(), time.Now(), nil, models.TaskTriggerCron, nil, keep); err != nil {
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

	as.Post(scheduledTasksURL+"/no-such-task/run", url.Values{}).AssertNotFound()
}

func TestScheduledTaskRunHistory(t *testing.T) {
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	ctx := client.Context()
	name := "prune-security-logs"
	older := models.ScheduledTaskRun{
		TaskName: name, StartedAt: time.Now().Add(-2 * time.Minute), FinishedAt: time.Now().Add(-2 * time.Minute),
		DurationMs: 10, Success: true, Trigger: models.TaskTriggerCron,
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
			props.Count("runs.data", 2)
			props.Equals("runs.data.0.id", newer.ID)
			props.Equals("runs.data.0.success", false)
			props.Equals("runs.data.0.trigger", models.TaskTriggerManual)
			props.Equals("runs.data.0.operator_name", admin.Name)
			props.Equals("runs.data.1.id", older.ID)
			props.Equals("runs.data.1.success", true)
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
