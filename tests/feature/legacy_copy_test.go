package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/commands"
	"app/internal/i18n"
	"app/models"
)

// Copy stored before it became i18n JSON was plain English; it still reads,
// as a literal.
func TestLegacyPlainCopyReadsAsLiteral(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	ctx := client.Context()
	first := commands.Tasks()[0]
	run := models.ScheduledTaskRun{
		TaskName: first.Name, StartedAt: time.Now().Add(-time.Minute), FinishedAt: time.Now(),
		Success: true, Trigger: models.TaskTriggerCron,
	}
	if err := model.Create(ctx, &run); err != nil {
		t.Fatal(err)
	}
	notice := models.Notification{UserID: admin.ID, Type: "system", Title: i18n.Key("notify.export_ready_title"), Body: i18n.Literal("x")}
	if err := model.Create(ctx, &notice); err != nil {
		t.Fatal(err)
	}
	for _, step := range []func() (int64, error){
		func() (int64, error) {
			return db.Table("scheduled_task_runs").WhereEq("id", run.ID).Update(ctx, db.Values{"output": "ran one\nran two"})
		},
		func() (int64, error) {
			return db.Table("notifications").WhereEq("id", notice.ID).Update(ctx, db.Values{"body": "Backup finished."})
		},
	} {
		if _, err := step(); err != nil {
			t.Fatal(err)
		}
	}

	client.ActingAs(&admin).Get(scheduledTasksURL).AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("tasks.0.last_run.output", "ran one\nran two")
		})
	got, err := model.Query[models.Notification]().Find(ctx, notice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Body.String() != "Backup finished." || got.Title.Key != "notify.export_ready_title" {
		t.Fatalf("notification = %+v, want plain body read as a literal and title kept", got)
	}
}
