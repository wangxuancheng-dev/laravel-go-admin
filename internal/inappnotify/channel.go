package inappnotify

import (
	"context"

	"go.laravel.com/model"
	"go.laravel.com/notification"

	"app/models"
)

// Notifiable receives in-app notifications stored on the notifications table.
type Notifiable interface {
	NotificationUserID() int64
}

// Message is an in-app notice written to the notifications table.
type Message struct {
	Type  string `json:"type"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

// Channel delivers Message values to each notifiable's user id.
var Channel = notification.NewChannel("inapp", Notifiable.NotificationUserID, send)

func send(ctx context.Context, userID int64, message Message) error {
	n := models.Notification{
		UserID: userID,
		Type:   message.Type,
		Title:  message.Title,
		Body:   message.Body,
	}
	return model.Create(ctx, &n)
}
