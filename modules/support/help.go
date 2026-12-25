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

	"app/authz"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/modules/settings"
)

// HelpShow is a tenant user's chat with the platform's agents: their latest
// one, or the form starting one. While the platform sends people to outside
// support links it sends them to one, and while support is off it says so.
func HelpShow(r *web.Request) *web.Response {
	who, stop := requesterOf(r)
	if stop != nil {
		return stop
	}
	platform := tenancy.AsPlatform(r)
	s, err := loadSettings(platform)
	if err != nil {
		return web.Fail(err)
	}
	switch {
	case s.Mode == ModeLinks && len(s.onlineLinks()) > 0:
		link, err := pick(platform, s.Strategy, "support:next-link", s.onlineLinks())
		if err != nil {
			return web.Fail(err)
		}
		return inertia.Location(link.URL)
	case s.Mode != ModeOwn:
		return inertia.Render("admin/help/Show", inertia.Props{"available": false, "conversation": nil})
	}
	c, err := latestHelp(platform, who, false)
	if err != nil {
		return web.Fail(err)
	}
	view, err := visitorThread(platform, c)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/help/Show", inertia.Props{
		"available": true, "open": openNow(platform, s), "conversation": liveChat(platform, view),
	})
}

type HelpForm struct {
	Body string `json:"body"`
}

func (f *HelpForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Body, rule.Required, rule.Max(2000)))
}

// HelpStore starts the user's chat with its first message, or adds the
// message to the chat they already have open.
func HelpStore(r *web.Request) *web.Response {
	form, err := r.Validate[HelpForm]()
	if err != nil {
		return web.Fail(err)
	}
	who, stop := requesterOf(r)
	if stop != nil {
		return stop
	}
	platform := tenancy.AsPlatform(r)
	s, err := loadSettings(platform)
	if err != nil {
		return web.Fail(err)
	}
	if s.Mode != ModeOwn {
		return web.Abort(http.StatusNotFound)
	}
	open, err := latestHelp(platform, who, true)
	if err != nil {
		return web.Fail(err)
	}
	if open != nil {
		_, err = post(platform, *open, Message{Sender: FromVisitor, Body: form.Body})
	} else {
		_, err = start(platform, startInput{
			Name: who.name, Email: who.email, Language: who.language, Body: form.Body,
			TenantID: &who.tenantID, RequesterID: &who.userID,
		}.from(r, r.Header.Get("Referer")), s)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("support.help.show")
}

// HelpMessageStore adds the user's message to their open chat.
func HelpMessageStore(r *web.Request) *web.Response {
	form, err := r.Validate[ReplyForm]()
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
	if open == nil {
		return i18n.Invalid(r, "body", "This chat has ended.")
	}
	if stop := throttleFiles(r, form, "user:"+strconv.FormatInt(who.userID, 10)); stop != nil {
		return stop
	}
	m, err := form.draft(platform, *open, FromVisitor, nil)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := post(platform, *open, m); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("support.help.show")
}

// requester is the tenant user asking for help.
type requester struct {
	tenantID, userID      int64
	name, email, language string
}

// requesterOf is the signed-in tenant user, or a 404 where there is no
// platform to ask: with tenancy off.
func requesterOf(r *web.Request) (requester, *web.Response) {
	tenant := tenancy.From(r).Tenant
	if !tenancy.Enabled(r) || tenant == nil {
		return requester{}, web.Abort(http.StatusNotFound)
	}
	u := authz.User(r)
	language := u.PreferredLocale()
	if language == "" {
		language = string(settings.DefaultLocale(r))
	}
	return requester{tenantID: tenant.ID, userID: u.ID, name: u.Name, email: u.Email, language: language}, nil
}

// latestHelp is the user's latest chat, or only an open one, from the
// platform database.
func latestHelp(platform context.Context, who requester, open bool) (*Conversation, error) {
	return latestBy(platform, &who.tenantID, who.userID, open)
}

// latestBy is the latest chat requesterID started, or only an open one: on
// the platform from tenantID's console, else as a member.
func latestBy(ctx context.Context, tenantID *int64, requesterID int64, open bool) (*Conversation, error) {
	q := model.Query[Conversation]().Where("requester_id", "=", requesterID)
	if tenantID == nil {
		q = q.WhereNull("tenant_id")
	} else {
		q = q.Where("tenant_id", "=", *tenantID)
	}
	if open {
		q = q.Where("status", "=", StatusOpen)
	}
	c, err := q.OrderByDesc("id").First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}
