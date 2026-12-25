package support

import (
	"context"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

// TagForm files a chat under one of Settings' categories, or none.
type TagForm struct {
	Tag string `json:"tag"`
}

func (f *TagForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Tag, rule.Max(30), rule.Func(tagOffered)))
}

func tagOffered(ctx context.Context, field validation.Field) error {
	s, err := storedSettings(ctx)
	if err != nil {
		return err
	}
	if field.String() != "" && !slices.Contains(s.Tags, field.String()) {
		return field.Fail("Choose a category from the list.")
	}
	return nil
}

// TagUpdate sets a chat's category, open or ended.
func TagUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[TagForm]()
	if err != nil {
		return web.Fail(err)
	}
	c, err := model.Query[Conversation]().FromRoute(r, "conversation")
	if err != nil {
		return web.Fail(err)
	}
	var tag any
	if form.Tag != "" {
		tag = form.Tag
	}
	if err := model.Update(r, &c, db.Values{"tag": tag}); err != nil {
		return web.Fail(err)
	}
	if err := announce(r, c.ID); err != nil {
		return web.Fail(err)
	}
	return backTo(r, c)
}
