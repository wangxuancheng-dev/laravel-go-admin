package support

import (
	"context"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/tenancy"
)

// HistoryQuery asks for the messages before the message Before, the
// earliest a chat page has so far, or for those saying Q.
type HistoryQuery struct {
	Before int64  `json:"before"`
	Q      string `json:"q"`
}

func (q *HistoryQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Before, rule.When(q.Q == "", rule.Required), rule.Min(0)),
		rule.Field(&q.Q, rule.Max(100)),
	)
}

// history answers a page scrolling back through c, read from ctx, with the
// messages before the one it asked for, or searching c with those that
// match: as the visitor sees them, or as the agent does, notes included.
func history(r *web.Request, ctx context.Context, c *Conversation, visitor bool) *web.Response {
	q, err := r.Query[HistoryQuery]()
	if err != nil {
		return web.Fail(err)
	}
	if c == nil {
		return web.JSON(map[string]any{"messages": []MessageView{}, "has_older": false})
	}
	language := c.VisitorLanguage
	if !visitor {
		language = agentLanguage(r, authz.User(r).ID)
	}
	messages, older, err := messagePage(ctx, *c, language, !visitor, q)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"messages": messages, "has_older": older})
}

// MessageIndex is a chat's earlier messages for the desk.
func MessageIndex(r *web.Request) *web.Response {
	c, err := model.Query[Conversation]().FromRoute(r, "conversation")
	if err != nil {
		return web.Fail(err)
	}
	return history(r, r, &c, false)
}

// VisitorMessageIndex is the visitor's chat's earlier messages.
func VisitorMessageIndex(r *web.Request) *web.Response {
	c, err := visitorConversation(r)
	if err != nil {
		return web.Fail(err)
	}
	return history(r, r, c, true)
}

// HelpMessageIndex is the tenant user's Help chat's earlier messages, from
// the platform's database.
func HelpMessageIndex(r *web.Request) *web.Response {
	who, stop := requesterOf(r)
	if stop != nil {
		return stop
	}
	platform := tenancy.AsPlatform(r)
	c, err := latestHelp(platform, who, false)
	if err != nil {
		return web.Fail(err)
	}
	return history(r, platform, c, true)
}
