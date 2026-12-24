package support

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
)

// QuickReplyForm is a canned answer; agents insert one with "/" in a reply.
type QuickReplyForm struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

func (f *QuickReplyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(60)),
		rule.Field(&f.Body, rule.Required, rule.Max(2000)),
	)
}

// QuickReplyStore adds a quick reply every agent of the console can use.
func QuickReplyStore(r *web.Request) *web.Response {
	form, err := r.Validate[QuickReplyForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Create(r, &QuickReply{Title: form.Title, Body: form.Body}); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Quick reply saved.")
	return web.Back()
}

func QuickReplyUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[QuickReplyForm]()
	if err != nil {
		return web.Fail(err)
	}
	reply, err := model.Query[QuickReply]().FromRoute(r, "reply")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &reply, db.Values{"title": form.Title, "body": form.Body}); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Quick reply saved.")
	return web.Back()
}

func QuickReplyDestroy(r *web.Request) *web.Response {
	reply, err := model.Query[QuickReply]().FromRoute(r, "reply")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &reply); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Quick reply deleted.")
	return web.Back()
}
