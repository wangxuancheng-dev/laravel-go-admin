package listeners

import (
	"context"
	"net/url"

	laravel "go.laravel.com"

	"app/actions"
	"app/events"
	"app/internal/i18n"
	"app/jobs"
	"app/models"
	"app/notifications"
)

// All lists the application's event listeners; Laravel doesn't discover them.
var All = []laravel.Listener{
	laravel.Listen(DeliverWebhooks),
	laravel.Listen(WelcomeNewUser),
	laravel.Listen(NotifyUserManagersOfNewUser),
	laravel.Listen(NotifyOperatorsOfFailedOperation),
}

// DeliverWebhooks reports its own failure instead of returning it: an error
// would stop every listener after it, and a queue outage shouldn't cost a new
// user their welcome.
func DeliverWebhooks(ctx context.Context, e events.Webhook) error {
	if err := jobs.DispatchWebhooks(ctx, e.WebhookEvent(), e.WebhookPayload()); err != nil {
		laravel.Report(ctx, err)
	}
	return nil
}

func WelcomeNewUser(ctx context.Context, e events.UserCreated) error {
	return actions.NotifyUser(ctx, e.UserID, notifications.Notice{
		Type: "welcome", Title: i18n.Key("notify.welcome_title"), Body: i18n.Key("notify.welcome_body"),
	})
}

// NotifyUserManagersOfNewUser tells everyone else who manages users, so a
// self sign-up or a colleague's addition doesn't go unnoticed.
func NotifyUserManagersOfNewUser(ctx context.Context, e events.UserCreated) error {
	key := "notify.user_created_body"
	if e.By == 0 {
		key = "notify.user_signed_up_body"
	}
	err := actions.NotifyOthersWith(ctx, e.By, "users.manage", notifications.Notice{
		Type:  models.NotifyUserCreated,
		Title: i18n.Key("notify.user_created_title"),
		Body:  i18n.Key(key, "name", e.Name, "email", e.Email),
		Href:  "/users?q=" + url.QueryEscape(e.Email),
	})
	if err != nil {
		laravel.Report(ctx, err)
	}
	return nil
}
