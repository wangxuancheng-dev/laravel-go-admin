package inappnotify

import (
	"context"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/notification"

	"app/internal/i18n"
	"app/models"
)

// Notifiable receives in-app notifications stored on the notifications table.
type Notifiable interface {
	NotificationUserID() int64
}

// Message is an in-app notice written to the notifications table.
type Message struct {
	Type  string    `json:"type"`
	Title i18n.Text `json:"title"`
	Body  i18n.Text `json:"body"`
	// Href is an optional console path for the full record behind an excerpt.
	Href string `json:"href,omitempty"`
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
	if href := strings.TrimSpace(message.Href); href != "" {
		n.Href = &href
	}
	return model.Create(ctx, &n)
}
