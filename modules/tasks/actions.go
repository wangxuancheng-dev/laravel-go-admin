package tasks

import (
	"context"

	"go.laravel.com/model"

	"app/events"
)

// The web and API handlers both go through these, so a side effect added here
// reaches every entry point.

func create(ctx context.Context, authorID int64, form *TaskForm) (Task, error) {
	task := Task{UserID: &authorID, Status: StatusOpen}
	if err := form.fill(&task); err != nil {
		return task, err
	}
	if err := model.Create(ctx, &task); err != nil {
		return task, err
	}
	events.Publish(ctx, Created{Task: task})
	return task, nil
}

func update(ctx context.Context, task *Task, form *TaskForm) error {
	if err := form.fill(task); err != nil {
		return err
	}
	if err := model.Save(ctx, task); err != nil {
		return err
	}
	events.Publish(ctx, Updated{Task: *task})
	return nil
}

func destroy(ctx context.Context, task *Task) error {
	if err := model.Delete(ctx, task); err != nil {
		return err
	}
	events.Publish(ctx, Deleted{Task: *task})
	return nil
}
