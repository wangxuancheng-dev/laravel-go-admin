package support

import (
	"context"
	"strconv"

	"go.laravel.com/broadcast"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/authz"
	"app/events"
	"app/internal/tenancy"
	"app/models"
)

// ChatUpdated tells open pages a chat changed: a message, a translation, its
// agent or its end. The visitor's channel is public, so it carries no text;
// pages reload what they show, as their own reader may see it.
type ChatUpdated struct {
	ConversationID int64               `json:"conversation_id"`
	Channels       []broadcast.Channel `json:"-"`
}

func (e ChatUpdated) BroadcastOn() []broadcast.Channel { return e.Channels }

func (ChatUpdated) BroadcastAs() string { return "support-chat.updated" }

// channelPrefix keeps each console's channels apart on the one Reverb app.
func channelPrefix(ctx context.Context) string {
	state := tenancy.From(ctx)
	switch {
	case onPlatform(ctx):
		return "platform."
	case state.Tenant != nil:
		return "tenants." + strconv.FormatInt(state.Tenant.ID, 10) + "."
	}
	return ""
}

// chatChannel is where a chat's visitor listens. Anyone may subscribe, and
// learns only when the chat changes.
func chatChannel(ctx context.Context, id int64) broadcast.Channel {
	return broadcast.Public(channelPrefix(ctx) + "support.chats." + strconv.FormatInt(id, 10))
}

// deskChannel is where the console's agents listen for every chat.
func deskChannel(ctx context.Context) broadcast.Channel {
	return broadcast.Private(channelPrefix(ctx) + "support.desk")
}

// announce tells the chat's visitor and the console's agents that it
// changed, once ctx's transaction commits. A broadcast that fails is
// reported, never failing the change: pages also poll.
func announce(ctx context.Context, id int64) error {
	return db.AfterCommit(ctx, func(ctx context.Context) error {
		events.Publish(ctx, ChatUpdated{ConversationID: id, Channels: []broadcast.Channel{chatChannel(ctx, id), deskChannel(ctx)}})
		return nil
	})
}

func channels(channel *routing.Channels) {
	channel.Private("support.desk", deskAuth(""))
	channel.Private("platform.support.desk", deskAuth("platform."))
	channel.Private("tenants.{tenant}.support.desk", func(r *web.Request, user *models.User) (bool, error) {
		return deskAuth("tenants."+r.PathValue("tenant")+".")(r, user)
	})
}

// deskAuth lets the console's agents, and only on their own console's host,
// listen on the desk channel named with prefix.
func deskAuth(prefix string) func(*web.Request, *models.User) (bool, error) {
	return func(r *web.Request, _ *models.User) (bool, error) {
		return prefix == channelPrefix(r) && authz.Can(r, replyPermission(r)), nil
	}
}

// liveOn makes a page prop reload when a chat on channel changes.
func liveOn(value any, channel broadcast.Channel) *inertia.Prop {
	return inertia.Live(value, ChatUpdated{Channels: []broadcast.Channel{channel}})
}

// liveChat is a visitor's chat as a page prop that reloads when it changes.
func liveChat(ctx context.Context, view *ThreadView) any {
	if view == nil {
		return nil
	}
	return liveOn(view, chatChannel(ctx, view.ID))
}
