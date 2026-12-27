package support

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/tenancy"
)

// MessageHide is a message one reader deleted for themselves: Reader is
// named as a MessageReaction's Reactor, and everyone else still sees it.
type MessageHide struct {
	ID        int64     `json:"id"`
	MessageID int64     `json:"message_id"`
	Reader    string    `json:"reader"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (MessageHide) TableName() string { return "support_message_hides" }

// hiddenBy matches, inside a query of support_messages, those reader hid.
func hiddenBy(reader string) *db.Query {
	return db.Table("support_message_hides").
		WhereColumn("support_message_hides.message_id", "=", "support_messages.id").WhereEq("reader", reader)
}

// hide drops the route's message of c from what reader sees; senders are
// the messages they may see. An ended chat's messages can be hidden too.
func hide(r *web.Request, ctx context.Context, c Conversation, senders []string, reader string, back *web.Response) *web.Response {
	id, err := r.PathInt("message")
	if err != nil {
		return web.Fail(err)
	}
	m, err := model.Query[Message]().WhereEq("conversation_id", c.ID).WhereIn("sender", senders).Find(ctx, id)
	if err != nil {
		return web.Fail(err)
	}
	if _, _, err := model.FirstOrCreate[MessageHide](ctx, db.Values{"message_id": m.ID, "reader": reader}, nil); err != nil {
		return web.Fail(err)
	}
	return back
}

// MessageHideStore deletes a message for the agent alone.
func MessageHideStore(r *web.Request) *web.Response {
	c, err := model.Query[Conversation]().FromRoute(r, "conversation")
	if err != nil {
		return web.Fail(err)
	}
	return hide(r, r, c, agentSees, agentReactor(authz.User(r).ID), backTo(r, c))
}

// VisitorMessageHideStore deletes a message of the visitor's chat for them
// alone.
func VisitorMessageHideStore(r *web.Request) *web.Response {
	c, err := visitorConversation(r)
	if err != nil {
		return web.Fail(err)
	}
	back := web.RedirectRoute("public.support.show")
	if c == nil {
		return back
	}
	return hide(r, r, *c, visitorSees, visitorReactor, back)
}

// HelpMessageHideStore deletes a message of the tenant user's chat with the
// platform for them alone.
func HelpMessageHideStore(r *web.Request) *web.Response {
	who, stop := requesterOf(r)
	if stop != nil {
		return stop
	}
	platform := tenancy.AsPlatform(r)
	c, err := latestHelp(platform, who, false)
	if err != nil {
		return web.Fail(err)
	}
	back := web.RedirectRoute("support.help.show")
	if c == nil {
		return back
	}
	return hide(r, platform, *c, visitorSees, visitorReactor, back)
}
