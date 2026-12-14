package feature_test

import (
	"strconv"
	"testing"

	"go.laravel.com/broadcast"
	"go.laravel.com/broadcasttest"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/storage"

	"app/events"
	"app/internal/tenancy"
	"app/jobs"
	"app/models"
	"app/oplog"
)

func TestExportOperationLogsBroadcastsProgress(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	fakes := broadcasttest.New(client)

	exp := models.Export{UserID: admin.ID, Kind: models.ExportKindOperationLogs, Status: models.ExportQueued}
	if err := model.Create(ctx, &exp); err != nil {
		t.Fatal(err)
	}

	queuetest.Attempt(t, ctx, jobs.ExportOperationLogs{ExportID: exp.ID, Filter: oplog.Filter{Tz: "UTC"}}).AssertSucceeded()

	channel := broadcast.Private(events.CsvJobsChannelName(ctx, admin.ID))
	fakes.AssertBroadcasted(func(e events.CsvJobUpdated, b broadcasttest.Broadcast) bool {
		return e.Scope == events.CsvJobScopeExport &&
			e.ID == exp.ID &&
			e.Status == models.ExportRunning &&
			len(b.Channels) == 1 &&
			b.Channels[0] == channel
	})
	fakes.AssertBroadcasted(func(e events.CsvJobUpdated, _ broadcasttest.Broadcast) bool {
		return e.ID == exp.ID && e.Status == models.ExportReady
	})
}

func TestImportUsersBroadcastsProgress(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	fakes := broadcasttest.New(client)

	job := models.ImportJob{UserID: admin.ID, Kind: models.ImportKindUsers, Status: models.ImportQueued}
	if err := model.Create(ctx, &job); err != nil {
		t.Fatal(err)
	}
	name := "import-users-" + strconv.FormatInt(job.ID, 10) + ".csv"
	csv := "name,email,password\nImport User,import-broadcast@example.com,Import123\n"
	if err := storage.Use("local").Put(ctx, tenancy.FilePath(ctx, "imports/"+name), []byte(csv)); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, &job, db.Values{"path": name}); err != nil {
		t.Fatal(err)
	}

	queuetest.Attempt(t, ctx, jobs.ImportUsers{ImportID: job.ID}).AssertSucceeded()

	fakes.AssertBroadcasted(func(e events.CsvJobUpdated, _ broadcasttest.Broadcast) bool {
		return e.Scope == events.CsvJobScopeImport && e.ID == job.ID && e.Status == models.ImportRunning
	})
	fakes.AssertBroadcasted(func(e events.CsvJobUpdated, _ broadcasttest.Broadcast) bool {
		return e.ID == job.ID && e.Status == models.ImportReady && e.Rows == 1
	})
}
