package notifications

import (
	"go.laravel.com/notification"

	"app/internal/inappnotify"
	"app/models"
)

// Notice is a short in-app alert for a user. Its email, when the user wants
// one, is sent by actions.notify through the workspace's mailer.
type Notice struct {
	Type  string
	Title string
	Body  string
}

func (n Notice) Messages(user *models.User) (notification.Messages, error) {
	return notification.Messages{Channels: []any{inappnotify.Message{
		Type:  n.Type,
		Title: n.Title,
		Body:  n.Body,
	}}}, nil
}
