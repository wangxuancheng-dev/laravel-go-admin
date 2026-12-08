package listeners

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/schedule"

	"app/actions"
	"app/commands"
	"app/models"
)

// RecordScheduledTask keeps the last runs for the platform's scheduled tasks
// page. TaskFinished fires for failures too, and reporting a storage error
// rather than returning it keeps one bad write from failing the task.
func RecordScheduledTask(ctx context.Context, e schedule.TaskFinished) error {
	result := e.Result
	finished := date.Now(ctx)
	expression := ""
	if def, ok := commands.TaskByName(result.Task.Name); ok {
		expression = def.Expression
	}
	err := actions.RecordScheduledTaskRun(ctx, result.Task.Name, finished.Add(-result.Duration), finished, result.Err, models.TaskTriggerCron, nil, actions.ScheduledTaskRunKeep(expression))
	if err != nil {
		laravel.Report(ctx, err)
	}
	return nil
}
