package support

import (
	"context"
	"net/http"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/tenancy"
	"app/modules/members"
)

// sessionConversation holds an anonymous visitor's chat, the only one they
// can read.
const sessionConversation = "support.conversation"

// VisitorShow answers /support as Settings choose: the visitor's chat (or
// the form starting one), a redirect to an outside support link, or 404
// while support is off.
func VisitorShow(r *web.Request) *web.Response {
	s, err := loadSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	switch {
	case s.Mode == ModeLinks && len(s.onlineLinks()) > 0:
		link, err := pick(r, s.Strategy, "support:next-link", s.onlineLinks())
		if err != nil {
			return web.Fail(err)
		}
		return web.Redirect(link.URL)
	case s.Mode == ModeLinks && len(s.Links) > 0:
		// Every link is offline: say so rather than a missing page.
		return inertia.Render("public/Support", inertia.Props{"open": false, "conversation": nil, "unavailable": true})
	case s.Mode != ModeOwn:
		return web.Abort(http.StatusNotFound)
	}
	c, err := visitorConversation(r)
	if err != nil {
		return web.Fail(err)
	}
	view, err := visitorThread(r, c)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("public/Support", inertia.Props{"open": openNow(r, s), "conversation": liveChat(r, view)})
}

type StartForm struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Language string `json:"language"`
	Body     string `json:"body"`
	// Page is where the visitor opened support from.
	Page string `json:"page"`
}

func (f *StartForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(60)),
		rule.Field(&f.Email, rule.Max(200), rule.Email),
		rule.Field(&f.Language, rule.Required, rule.Regex(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})?$`)),
		rule.Field(&f.Body, rule.Required, rule.Max(2000)),
		rule.Field(&f.Page, rule.Max(2000)),
	)
}

// VisitorStore starts a chat with the visitor's first message.
func VisitorStore(r *web.Request) *web.Response {
	s, err := loadSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	if s.Mode != ModeOwn {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[StartForm]()
	if err != nil {
		return web.Fail(err)
	}
	if stop := refuseBlocked(r); stop != nil {
		return stop
	}
	in := startInput{Name: form.Name, Email: form.Email, Language: form.Language, Body: form.Body}.from(r, form.Page)
	if m := members.Current(r); m != nil {
		open, err := memberConversation(r, m.ID, true)
		if err != nil {
			return web.Fail(err)
		}
		if open != nil {
			if _, err := post(r, *open, Message{Sender: FromVisitor, Body: form.Body}); err != nil {
				return web.Fail(err)
			}
			return web.RedirectRoute("public.support.show")
		}
		in.Name, in.Email, in.RequesterID = m.Name, m.Email, &m.ID
	}
	c, err := start(r, in, s)
	if err != nil {
		return web.Fail(err)
	}
	r.Session().Put(tenancy.Key(r, sessionConversation), strconv.FormatInt(c.ID, 10))
	return web.RedirectRoute("public.support.show")
}

// VisitorMessageStore adds the visitor's message to their open chat.
func VisitorMessageStore(r *web.Request) *web.Response {
	form, err := r.Validate[ReplyForm]()
	if err != nil {
		return web.Fail(err)
	}
	c, err := visitorConversation(r)
	if err != nil {
		return web.Fail(err)
	}
	if c == nil {
		return web.RedirectRoute("public.support.show")
	}
	if c.Status != StatusOpen {
		return i18n.Invalid(r, "body", "This chat has ended.")
	}
	if stop := refuseBlocked(r); stop != nil {
		return stop
	}
	if stop := throttleFiles(r, form, "ip:"+r.IPNetwork()); stop != nil {
		return stop
	}
	m, err := form.draft(r, *c, FromVisitor, nil)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := post(r, *c, m); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("public.support.show")
}

// visitorConversation is the visitor's latest chat: a signed-in member's
// from any device, else the one this browser started.
func visitorConversation(r *web.Request) (*Conversation, error) {
	if m := members.Current(r); m != nil {
		return memberConversation(r, m.ID, false)
	}
	raw, _ := r.Session().Value[string](tenancy.Key(r, sessionConversation))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil, nil
	}
	return findConversation(r, id)
}

func findConversation(ctx context.Context, id int64) (*Conversation, error) {
	c, err := model.Query[Conversation]().Find(ctx, id)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// memberConversation is the member's latest chat, or only an open one.
func memberConversation(ctx context.Context, memberID int64, open bool) (*Conversation, error) {
	return latestBy(ctx, nil, memberID, open)
}
