package listeners

import (
	"context"

	laravel "go.laravel.com"

	"app/actions"
	"app/events"
	"app/jobs"
)

// All lists the application's event listeners; Laravel doesn't discover them.
var All = []laravel.Listener{
	laravel.Listen(DeliverWebhooks),
	laravel.Listen(WelcomeNewUser),
	laravel.Listen(NotifyOperatorsOfFailedOperation),
	laravel.Listen(RecordScheduledTask),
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
	return actions.NotifyUser(ctx, e.UserID, "welcome", "Welcome", "Your account is ready.")
}
