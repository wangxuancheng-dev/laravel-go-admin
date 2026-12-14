package middleware

import (
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
)

// TrackActivity records when a signed-in user last used a console. An
// impersonated session is skipped so an operator's visit doesn't show the
// tenant user as online.
type TrackActivity struct{}

func (TrackActivity) Handle(r *web.Request, next web.Next) *web.Response {
	user := authz.User(r)
	if user == nil || user.ID == 0 || r.Session().Get("impersonating") != nil {
		return next(r)
	}
	_ = actions.TouchActivity(r, user.ID)
	_ = actions.TouchDevice(r)
	return next(r)
}
