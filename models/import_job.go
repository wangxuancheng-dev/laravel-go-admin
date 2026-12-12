package models

import "time"

const (
	ImportQueued  = "queued"
	ImportRunning = "running"
	ImportReady   = "ready"
	ImportFailed  = "failed"

	ImportKindUsers = "users"

	// ImportDir is where uploaded CSVs and their error reports live on the
	// private disk.
	ImportDir = "imports"
)

type ImportJob struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Kind      string    `json:"kind"`
	Status    string    `json:"status"`
	Path      *string   `json:"path"`
	ErrorPath *string   `json:"error_path"`
	Error     *string   `json:"error"`
	Rows      int64     `json:"rows"`
	Failed    int64     `json:"failed"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	User      *User     `json:"user,omitzero" model:"belongs_to"`
}
