package middleware

import (
	"go.laravel.com/auth"
	"go.laravel.com/log"
	"go.laravel.com/web"

	"app/internal/tenancy"
)

// LogContext attaches resolved tenant_id and authenticated user_id to the
// request's structured log context. Values always come from server-side
// resolution/authentication, never from client-supplied headers.
type LogContext struct{}

func (LogContext) Handle(r *web.Request, next web.Next) *web.Response {
	var args []any
	if t := tenancy.From(r).Tenant; t != nil {
		args = append(args, "tenant_id", t.ID)
	}
	if id := auth.ID(r); id != "" {
		args = append(args, "user_id", id)
	}
	if len(args) > 0 {
		r = r.WithContext(log.With(r, args...))
	}
	return next(r)
}
