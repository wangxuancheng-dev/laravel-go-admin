package notifications

import (
	"context"

	"go.laravel.com/notification"
)

// GroupNotice is a team alert posted to a group chat rather than to a user.
// Message is the post in the form its channel takes, from a
// module.GroupChannel.
type GroupNotice struct {
	Message any
}

func (n GroupNotice) Messages(context.Context, notification.Routes) (notification.Messages, error) {
	return notification.Messages{Channels: []any{n.Message}}, nil
}
