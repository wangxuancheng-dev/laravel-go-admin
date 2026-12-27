package support

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/tenancy"
)

// reactionEmojis are the reactions a message may get; a fixed few keep the
// row of them short and the input easy to check.
var reactionEmojis = []string{"👍", "❤️", "😂", "😮", "😢", "🙏"}

// MessageReaction is one reader's reaction to a message: Reactor is
// "visitor" for the chat's visitor, or "user:{id}" for an agent.
type MessageReaction struct {
	ID        int64     `json:"id"`
	MessageID int64     `json:"message_id"`
	Reactor   string    `json:"reactor"`
	Emoji     string    `json:"emoji"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (MessageReaction) TableName() string { return "support_message_reactions" }

// ReactionView is how many gave a message one emoji, and whether the
// reader is among them.
type ReactionView struct {
	Emoji string `json:"emoji"`
	Count int    `json:"count"`
	Mine  bool   `json:"mine"`
}

const visitorReactor = "visitor"

// visitorSees and agentSees are the senders whose messages each side may
// react to or hide.
var (
	visitorSees = []string{FromVisitor, FromAgent, FromBot}
	agentSees   = []string{FromVisitor, FromAgent, FromBot, FromNote}
)

func agentReactor(id int64) string { return "user:" + strconv.FormatInt(id, 10) }

// ReactionForm is the emoji a reader picks for a message.
type ReactionForm struct {
	Emoji string `json:"emoji"`
}

func (f *ReactionForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Emoji, rule.Required, rule.In(reactionEmojis...)))
}

// react gives reactor's reaction emoji to message id of c, taking it back
// when it is already theirs; a reader has one reaction a message. senders
// are the messages reactor may see.
func react(ctx context.Context, c Conversation, id int64, senders []string, reactor, emoji string) error {
	m, err := model.Query[Message]().WhereEq("conversation_id", c.ID).WhereIn("sender", senders).
		WhereNull("recalled_at").Find(ctx, id)
	if err != nil {
		return err
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		mine := func() *model.Builder[MessageReaction] {
			return model.Query[MessageReaction]().WhereEq("message_id", m.ID).WhereEq("reactor", reactor)
		}
		had, err := mine().WhereEq("emoji", emoji).Count(tx)
		if err != nil {
			return err
		}
		if _, err := mine().Delete(tx); err != nil {
			return err
		}
		if had == 0 {
			if err := model.Create(tx, &MessageReaction{MessageID: m.ID, Reactor: reactor, Emoji: emoji}); err != nil {
				return err
			}
		}
		return announce(tx, c.ID)
	})
}

// reactionsFor are the reactions to messages by message id, as reactor
// sees them, each emoji in the order it was first given.
func reactionsFor(ctx context.Context, messages []Message, reactor string) (map[int64][]ReactionView, error) {
	out := map[int64][]ReactionView{}
	ids := make([]int64, len(messages))
	for i, m := range messages {
		ids[i] = m.ID
	}
	if len(ids) == 0 {
		return out, nil
	}
	all, err := model.Query[MessageReaction]().WhereIn("message_id", ids).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range all {
		views := out[r.MessageID]
		at := -1
		for i, v := range views {
			if v.Emoji == r.Emoji {
				at = i
			}
		}
		if at < 0 {
			views = append(views, ReactionView{Emoji: r.Emoji})
			at = len(views) - 1
		}
		views[at].Count++
		views[at].Mine = views[at].Mine || r.Reactor == reactor
		out[r.MessageID] = views
	}
	return out, nil
}

// MessageReactionStore gives or takes back the agent's reaction to a
// message of an open chat, notes included.
func MessageReactionStore(r *web.Request) *web.Response {
	form, err := r.Validate[ReactionForm]()
	if err != nil {
		return web.Fail(err)
	}
	c, stop := findOpen(r)
	if stop != nil {
		return stop
	}
	id, err := r.PathInt("message")
	if err != nil {
		return web.Fail(err)
	}
	if err := react(r, c, id, agentSees, agentReactor(authz.User(r).ID), form.Emoji); err != nil {
		return web.Fail(err)
	}
	return backTo(r, c)
}

// VisitorMessageReactionStore gives or takes back the visitor's reaction to
// a message of their open chat.
func VisitorMessageReactionStore(r *web.Request) *web.Response {
	form, err := r.Validate[ReactionForm]()
	if err != nil {
		return web.Fail(err)
	}
	c, err := visitorConversation(r)
	if err != nil {
		return web.Fail(err)
	}
	back := web.RedirectRoute("public.support.show")
	if c == nil || c.Status != StatusOpen {
		return back
	}
	return visitorReact(r, r, *c, form.Emoji, back)
}

// HelpMessageReactionStore gives or takes back the tenant user's reaction to
// a message of their open chat with the platform.
func HelpMessageReactionStore(r *web.Request) *web.Response {
	form, err := r.Validate[ReactionForm]()
	if err != nil {
		return web.Fail(err)
	}
	who, stop := requesterOf(r)
	if stop != nil {
		return stop
	}
	platform := tenancy.AsPlatform(r)
	open, err := latestHelp(platform, who, true)
	if err != nil {
		return web.Fail(err)
	}
	back := web.RedirectRoute("support.help.show")
	if open == nil {
		return back
	}
	return visitorReact(r, platform, *open, form.Emoji, back)
}

func visitorReact(r *web.Request, ctx context.Context, c Conversation, emoji string, back *web.Response) *web.Response {
	id, err := r.PathInt("message")
	if err != nil {
		return web.Fail(err)
	}
	if err := react(ctx, c, id, visitorSees, visitorReactor, emoji); err != nil {
		return web.Fail(err)
	}
	return back
}
