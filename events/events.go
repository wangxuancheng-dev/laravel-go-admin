// Package events holds core domain events (users) and the contracts listeners
// rely on. Each module keeps its own events next to its model.
package events

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/event"
)

// Webhook is a domain event that subscribed endpoints receive as an outgoing
// webhook.
type Webhook interface {
	WebhookEvent() string
	WebhookPayload() map[string]any
}

// Publish notifies listeners of a change that is already saved. A failing side
// effect must not fail that change, so its error is reported instead.
func Publish(ctx context.Context, e any) {
	if err := event.Dispatch(ctx, e); err != nil {
		laravel.Report(ctx, err)
	}
}
