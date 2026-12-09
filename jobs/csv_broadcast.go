package jobs

import (
	"context"

	"app/events"
	"app/models"
)

func publishExport(ctx context.Context, exp models.Export) {
	errMsg := ""
	if exp.Error != nil {
		errMsg = *exp.Error
	}
	events.Publish(ctx, events.NewCsvJobUpdated(ctx, exp.UserID, events.CsvJobUpdated{
		Scope:  events.CsvJobScopeExport,
		ID:     exp.ID,
		Kind:   exp.Kind,
		Status: exp.Status,
		Rows:   exp.Rows,
		Error:  errMsg,
	}))
}

func publishImport(ctx context.Context, job models.ImportJob, processed int64) {
	errMsg := ""
	if job.Error != nil {
		errMsg = *job.Error
	}
	events.Publish(ctx, events.NewCsvJobUpdated(ctx, job.UserID, events.CsvJobUpdated{
		Scope:     events.CsvJobScopeImport,
		ID:        job.ID,
		Kind:      job.Kind,
		Status:    job.Status,
		Rows:      job.Rows,
		Failed:    job.Failed,
		Processed: processed,
		Error:     errMsg,
	}))
}
