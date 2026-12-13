// Package oplog records mutating requests of signed-in users in the console's own database.
package oplog

import (
	"log/slog"
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

type Middleware struct{}

func (Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		// Buffer/parse input before the handler so multipart bodies remain
		// readable for framework ParseInput, and so we still have a copy after.
		r = stashInput(r)
	}

	// Capture before the handler: logout (and similar) clear the session first.
	var userID *int64
	if user := models.CurrentUser(r); user != nil {
		userID = &user.ID
	}

	res := next(r)

	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		if err := record(r, res, userID); err != nil {
			slog.ErrorContext(r, "Operation log couldn't be written.", "error", err)
		}
	}

	return res
}

func record(r *web.Request, res *web.Response, userID *int64) error {
	entry := models.OperationLog{
		UserID:    userID,
		Method:    r.Method,
		Path:      r.URL.Path,
		IP:        new(r.IP()),
		UserAgent: new(r.Header.Get("User-Agent")),
		Changes:   changesFrom(r),
	}
	if res != nil {
		entry.Status = int64(res.Status)
		// A form that fails validation redirects back like one that saved;
		// record it as the 422 it is so the log doesn't read it as a change.
		if entry.Status < 400 && len(r.Session().ErrorBags()) > 0 {
			entry.Status = http.StatusUnprocessableEntity
		}
	}

	return model.Create(r, &entry)
}
