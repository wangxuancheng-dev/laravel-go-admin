package middleware

import (
	"go.laravel.com/web"

	"app/internal/i18n"
)

// Locale stores the visitor's language on the request context for i18n.T.
type Locale struct{}

func (Locale) Handle(r *web.Request, next web.Next) *web.Response {
	return next(r.WithContext(i18n.WithLocale(r.Context(), i18n.Detect(r))))
}
