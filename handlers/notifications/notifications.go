package notifications

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/tenancy"
)

func Index(r *web.Request) *web.Response {
	user := authz.User(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	items, err := actions.ListNotifications(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.JSON(map[string]any{"data": items})
	}
	return inertia.Render("admin/notifications/Index", inertia.Props{"notifications": items})
}

func Update(r *web.Request) *web.Response {
	user := authz.User(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	id, err := r.PathInt("notification")
	if err != nil {
		return web.Fail(auth.Deny("Notification not found."))
	}
	if err := actions.MarkNotificationRead(r, user.ID, id); err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.NoContent()
	}
	return web.Redirect(tenancy.Path(r, "/notifications"))
}

func MarkAll(r *web.Request) *web.Response {
	user := authz.User(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	if err := actions.MarkAllNotificationsRead(r, user.ID); err != nil {
		return web.Fail(err)
	}
	if r.ExpectsJSON() {
		return web.NoContent()
	}
	return web.Redirect(tenancy.Path(r, "/notifications"))
}
