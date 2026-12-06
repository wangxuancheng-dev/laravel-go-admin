package notifications

import (
	"go.laravel.com/notification"

	"plugins/feishu"
)

// GroupNotice is a team alert posted to a group chat rather than to a user.
type GroupNotice struct {
	Title string
	Body  string
}

func (n GroupNotice) Messages(notification.Routes) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{feishu.BotMessage{Title: n.Title, Text: n.Body}},
	}, nil
}

// FeishuGroup addresses a GroupNotice to a Feishu group bot.
func FeishuGroup(route feishu.BotRoute) notification.Routes {
	return notification.Routes{feishu.BotChannelName: route}
}
