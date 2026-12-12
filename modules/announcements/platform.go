package announcements

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
	"app/internal/queryutil"
	"app/internal/softdelete"
)

// PlatformForm is Form for a broadcast. Its body may not use media: refs,
// which would name files of the platform's library, not each tenant's.
type PlatformForm struct {
	Title     string `json:"title"`
	Body      string `json:"body"`
	Published bool   `json:"published"`
	Pinned    bool   `json:"pinned"`
}

func (f *PlatformForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(200)),
		rule.Field(&f.Body, rule.Required, rule.Max(20000), rule.NotRegex(`media:\d+`)),
	)
}

func (f *PlatformForm) fill(ctx context.Context, a *PlatformAnnouncement) {
	now := date.Now(ctx)
	a.Title = f.Title
	a.Body = f.Body
	a.PinnedAt = stamped(a.PinnedAt, f.Pinned, now)
	a.PublishedAt = stamped(a.PublishedAt, f.Published, now)
}

func PlatformIndex(r *web.Request) *web.Response {
	page, err := model.Query[PlatformAnnouncement]().Scope(softdelete.Alive[PlatformAnnouncement]).With("author").
		OrderByRaw("pinned_at is null").OrderByDesc("pinned_at").OrderByDesc("id").
		Paginate(r, queryutil.Page(r, 15))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("platform/announcements/Index", inertia.Props{
		"announcements": page.WithQueryString(),
	})
}

func PlatformCreate(r *web.Request) *web.Response {
	return inertia.Render("platform/announcements/Form", inertia.Props{"announcement": nil})
}

func PlatformStore(r *web.Request) *web.Response {
	form, err := r.Validate[PlatformForm]()
	if err != nil {
		return web.Fail(err)
	}
	authorID, err := authz.AuthorID(r)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := createPlatform(r, authorID, &form); err != nil {
		return web.Fail(err)
	}

	i18n.Flash(r, "status", "announcements.created")
	return web.RedirectRoute("platform.announcements.index")
}

func PlatformEdit(r *web.Request) *web.Response {
	a, err := findPlatform(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("platform/announcements/Form", inertia.Props{"announcement": a})
}

func PlatformUpdate(r *web.Request) *web.Response {
	a, err := findPlatform(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[PlatformForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := updatePlatform(r, &a, &form); err != nil {
		return web.Fail(err)
	}

	i18n.Flash(r, "status", "announcements.updated")
	return web.RedirectRoute("platform.announcements.index")
}

func PlatformDestroy(r *web.Request) *web.Response {
	a, err := findPlatform(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := trashPlatform(r, &a); err != nil {
		return web.Fail(err)
	}

	i18n.Flash(r, "status", "announcements.deleted")
	return web.RedirectRoute("platform.announcements.index")
}

func PlatformPinStore(r *web.Request) *web.Response {
	return pinPlatform(r, true)
}

func PlatformPinDestroy(r *web.Request) *web.Response {
	return pinPlatform(r, false)
}

func pinPlatform(r *web.Request, pinned bool) *web.Response {
	a, err := findPlatform(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := setPlatformPinned(r, &a, pinned); err != nil {
		return web.Fail(err)
	}

	if pinned {
		i18n.Flash(r, "status", "announcements.pinned")
	} else {
		i18n.Flash(r, "status", "announcements.unpinned")
	}
	return web.Back()
}

func findPlatform(r *web.Request) (PlatformAnnouncement, error) {
	return model.Query[PlatformAnnouncement]().Scope(softdelete.Alive[PlatformAnnouncement]).FromRoute(r, "announcement")
}
