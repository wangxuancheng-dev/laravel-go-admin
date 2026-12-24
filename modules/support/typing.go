package support

import (
	"context"

	"go.laravel.com/broadcast"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/events"
	"app/internal/tenancy"
)

// ChatTyping tells the other side someone is typing in a chat. It is only
// broadcast, never stored: pages show it for a few seconds.
type ChatTyping struct {
	ConversationID int64               `json:"conversation_id"`
	From           string              `json:"from"`
	Channels       []broadcast.Channel `json:"-"`
}

func (e ChatTyping) BroadcastOn() []broadcast.Channel { return e.Channels }

func (ChatTyping) BroadcastAs() string { return "support-chat.typing" }

func typing(ctx context.Context, c *Conversation, from string, to broadcast.Channel) *web.Response {
	if c != nil && c.Status == StatusOpen {
		events.Publish(ctx, ChatTyping{ConversationID: c.ID, From: from, Channels: []broadcast.Channel{to}})
	}
	return web.NoContent()
}

// TypingStore tells the visitor an agent is typing.
func TypingStore(r *web.Request) *web.Response {
	c, err := model.Query[Conversation]().FromRoute(r, "conversation")
	if err != nil {
		return web.Fail(err)
	}
	return typing(r, &c, FromAgent, chatChannel(r, c.ID))
}

// VisitorTypingStore tells the agents the visitor is typing.
func VisitorTypingStore(r *web.Request) *web.Response {
	c, err := visitorConversation(r)
	if err != nil {
		return web.Fail(err)
	}
	return typing(r, c, FromVisitor, deskChannel(r))
}

// HelpTypingStore tells the platform's agents a tenant user is typing.
func HelpTypingStore(r *web.Request) *web.Response {
	who, stop := requesterOf(r)
	if stop != nil {
		return stop
	}
	platform := tenancy.AsPlatform(r)
	c, err := latestHelp(platform, who, true)
	if err != nil {
		return web.Fail(err)
	}
	return typing(platform, c, FromVisitor, deskChannel(platform))
}
