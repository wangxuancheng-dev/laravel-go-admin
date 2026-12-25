package notifications

import (
	"context"

	"go.laravel.com/notification"

	"app/internal/i18n"
	"app/internal/inappnotify"
	"app/models"
)

// Notice is a short in-app alert for a user. Its email, when the user wants
// one, is sent by actions.notify through the workspace's mailer.
type Notice struct {
	Type  string
	Title i18n.Text
	Body  i18n.Text
	// Href is an optional page for the full record behind Body, as a path in
	// the reader's console without its prefix (/admin or /platform).
	Href string
}

func (n Notice) Messages(_ context.Context, user *models.User) (notification.Messages, error) {
	return notification.Messages{Channels: []any{inappnotify.Message{
		Type:  n.Type,
		Title: n.Title,
		Body:  n.Body,
		Href:  n.Href,
	}}}, nil
}
