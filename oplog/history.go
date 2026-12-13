package oplog

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"go.laravel.com/model"

	"app/models"
)

// HistoryLimit is how many of a record's latest operations History returns.
const HistoryLimit = 50

// Entry is one change made to a record, as its history timeline shows it.
type Entry struct {
	ID     int64  `json:"id"`
	Method string `json:"method"`
	// Action is the path below the record's own, such as "/disable", or ""
	// for the record itself; with Method it names what was done.
	Action    string         `json:"action"`
	Actor     *Actor         `json:"actor"`
	Input     map[string]any `json:"input,omitempty"`
	Before    map[string]any `json:"before,omitempty"`
	After     map[string]any `json:"after,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}

// Actor is who made a change; nil when their account is gone.
type Actor struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// History returns the successful operations on the record at path, newest
// first: requests to path itself and to the sub-resources below it. path is
// the record's URL with the console's prefix, such as "/users/5"; it is
// matched with LIKE, so it must hold no % or _. Requests that failed,
// including forms that failed validation, changed nothing and are left out.
func History(ctx context.Context, path string, limit int) ([]Entry, error) {
	path = strings.TrimRight(path, "/")
	rows, err := model.Query[models.OperationLog]().
		With("user").
		WhereGroup(func(q *model.Builder[models.OperationLog]) *model.Builder[models.OperationLog] {
			return q.Where("path", "=", path).OrWhere("path", "like", path+"/%")
		}).
		Where("status", "<", 400).
		OrderByDesc("id").
		Limit(limit).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, len(rows))
	for i, row := range rows {
		out[i] = entryOf(row, path)
	}
	return out, nil
}

func entryOf(row models.OperationLog, path string) Entry {
	entry := Entry{
		ID:        row.ID,
		Method:    row.Method,
		Action:    strings.TrimPrefix(row.Path, path),
		CreatedAt: row.CreatedAt,
	}
	if row.User != nil {
		entry.Actor = &Actor{ID: row.User.ID, Name: row.User.Name, Email: row.User.Email}
	}
	if row.Changes != nil {
		var changes struct {
			Input  map[string]any `json:"input"`
			Before map[string]any `json:"before"`
			After  map[string]any `json:"after"`
		}
		if json.Unmarshal([]byte(*row.Changes), &changes) == nil {
			entry.Input, entry.Before, entry.After = changes.Input, changes.Before, changes.After
		}
	}
	return entry
}
