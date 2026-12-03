package notifications

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Stream sends SSE heartbeats and unread counts for ~2 minutes.
func Stream(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(401)
	}
	return web.EventStream{
		WithoutEndEvent: true,
		KeepAlive:       15 * time.Second,
		Stream: func(send func(web.Event) error) error {
			deadline := date.Now(r).Add(2 * time.Minute)
			var last int
			for date.Now(r).Before(deadline) {
				select {
				case <-r.Done():
					return nil
				default:
				}
				count, err := actions.UnreadNotificationCount(r, user.ID)
				if err != nil {
					return err
				}
				if count != last {
					last = count
					if err := send(web.Event{Name: "unread", Data: map[string]int{"count": count}}); err != nil {
						return err
					}
				}
				latest, err := model.Query[models.Notification]().
					Where("user_id", "=", user.ID).
					OrderByDesc("id").
					First(r)
				if err == nil {
					_ = send(web.Event{Name: "ping", Data: map[string]any{"latest_id": latest.ID, "unread": count}})
				}
				timer := time.NewTimer(3 * time.Second)
				select {
				case <-r.Done():
					timer.Stop()
					return nil
				case <-timer.C:
				}
			}
			return nil
		},
	}.Response()
}
