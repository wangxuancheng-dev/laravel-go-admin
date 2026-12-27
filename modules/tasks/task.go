package tasks

import (
	"time"

	"app/models"
)

type Task struct {
	ID int64 `json:"id"`
	// UserID is who created the task, nil once their account is deleted for good.
	UserID      *int64       `json:"user_id"`
	Title       string       `json:"title"`
	Description *string      `json:"description"`
	Status      string       `json:"status"`
	DueAt       *time.Time   `json:"due_at"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	User        *models.User `json:"user,omitzero" model:"belongs_to"`
}

const (
	StatusOpen  = "open"
	StatusDoing = "doing"
	StatusDone  = "done"
)

// statuses is every status a task can take; forms, bulk edits and the list
// filter all accept exactly these.
var statuses = []string{StatusOpen, StatusDoing, StatusDone}
