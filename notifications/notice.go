package notifications

import (
	"fmt"

	"go.laravel.com/mail"
	"go.laravel.com/notification"

	"app/internal/inappnotify"
	"app/models"
)

// Notice is a short mail and/or in-app alert for a user. From and ReplyTo
// are the workspace's sender (mails.SenderFor), when it has one.
type Notice struct {
	Type    string
	Title   string
	Body    string
	Mail    bool
	InApp   bool
	From    mail.Address
	ReplyTo []mail.Address
}

func (n Notice) Messages(user *models.User) (notification.Messages, error) {
	var messages notification.Messages
	if n.Mail {
		messages.Mail = mail.Message{
			From:    n.From,
			ReplyTo: n.ReplyTo,
			Subject: n.Title,
			Text:    fmt.Sprintf("%s\n\n%s", n.Title, n.Body),
		}
	}
	if n.InApp {
		messages.Channels = append(messages.Channels, inappnotify.Message{
			Type:  n.Type,
			Title: n.Title,
			Body:  n.Body,
		})
	}
	return messages, nil
}
