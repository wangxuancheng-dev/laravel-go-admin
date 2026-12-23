package announcements

import (
	"context"
	"strings"

	"go.laravel.com/auth"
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
	"app/modules/media"
)

type Form struct {
	Title     string `json:"title"`
	Body      string `json:"body"`
	Published bool   `json:"published"`
	Pinned    bool   `json:"pinned"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(200)),
		rule.Field(&f.Body, rule.Required, rule.Max(20000)),
	)
}

func (f *Form) fill(ctx context.Context, a *Announcement) {
	now := date.Now(ctx)
	a.Title = f.Title
	a.Body = f.Body
	a.PinnedAt = stamped(a.PinnedAt, f.Pinned, now)
	a.PublishedAt = stamped(a.PublishedAt, f.Published, now)
}

type IndexQuery struct {
	Q      string `json:"q"`
	Unread string `json:"unread"`
	Status string `json:"status"`
	Source string `json:"source"`
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Q, rule.Max(100)),
		rule.Field(&q.Unread, rule.In("", "1")),
		rule.Field(&q.Status, rule.In("", "unread", "draft")),
		rule.Field(&q.Source, rule.In("", "platform", "workspace")),
	)
}

// Row is an announcement as the viewer sees it.
type Row struct {
	Announcement
	Read bool `json:"read"`
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	userID, err := authz.AuthorID(r)
	if err != nil {
		return web.Fail(err)
	}
	manage := canManage(r)

	query := visible(manage).With("author")
	if term := strings.TrimSpace(q.Q); term != "" {
		query = queryutil.WhereStartsWith(r, query, term, "title")
	}
	status := q.Status
	if status == "" && q.Unread == "1" {
		status = "unread"
	}
	switch status {
	case "unread":
		query = unread(query, userID)
	case "draft":
		query = query.WhereNull("published_at")
	}
	switch q.Source {
	case "platform":
		query = query.WhereNotNull("platform_id")
	case "workspace":
		query = query.WhereNull("platform_id")
	}
	page, err := query.OrderByRaw("pinned_at is null").OrderByDesc("pinned_at").OrderByDesc("id").
		Paginate(r, queryutil.Page(r, 15))
	if err != nil {
		return web.Fail(err)
	}
	read, err := readIDs(r, userID, page.Items())
	if err != nil {
		return web.Fail(err)
	}
	mediaURLs, err := mediaURLs(r, page.Items())
	if err != nil {
		return web.Fail(err)
	}
	unreadCount, err := unread(visible(manage), userID).Count(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("admin/announcements/Index", inertia.Props{
		"announcements": page.WithQueryString().Map(func(a Announcement) Row { return Row{Announcement: a, Read: read[a.ID]} }),
		"media_urls":    mediaURLs,
		"unread_count":  unreadCount,
		"q":             strings.TrimSpace(q.Q),
		"status":        status,
		"source":        q.Source,
	})
}

func Show(r *web.Request) *web.Response {
	a, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	userID, err := authz.AuthorID(r)
	if err != nil {
		return web.Fail(err)
	}
	if a.PublishedAt != nil {
		if err := markRead(r, userID, a.ID); err != nil {
			return web.Fail(err)
		}
	}
	read, err := readIDs(r, userID, []Announcement{a})
	if err != nil {
		return web.Fail(err)
	}
	mediaURLs, err := media.PublicURLsForBody(r, a.Body)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/announcements/Show", inertia.Props{
		"announcement": Row{Announcement: a, Read: read[a.ID]},
		"media_urls":   mediaURLs,
	})
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("admin/announcements/Form", inertia.Props{
		"announcement": nil,
		"media_urls":   map[string]string{},
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	authorID, err := authz.AuthorID(r)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := create(r, authorID, &form); err != nil {
		return web.Fail(err)
	}

	i18n.Flash(r, "status", "Announcement created.")
	return web.RedirectRoute("announcements.index")
}

func Edit(r *web.Request) *web.Response {
	a, err := editable(r)
	if err != nil {
		return web.Fail(err)
	}
	mediaURLs, err := media.PublicURLsForBody(r, a.Body)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/announcements/Form", inertia.Props{
		"announcement": a,
		"media_urls":   mediaURLs,
	})
}

func Update(r *web.Request) *web.Response {
	a, err := editable(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	if err := update(r, &a, &form); err != nil {
		return web.Fail(err)
	}

	i18n.Flash(r, "status", "Announcement updated.")
	return web.RedirectRoute("announcements.index")
}

// Destroy also removes a platform copy for this workspace only; the platform's
// next change to it doesn't bring it back.
func Destroy(r *web.Request) *web.Response {
	a, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := trash(r, &a); err != nil {
		return web.Fail(err)
	}

	i18n.Flash(r, "status", "Announcement deleted.")
	return web.RedirectRoute("announcements.index")
}

// ReadStore marks the announcement read for the signed-in user.
func ReadStore(r *web.Request) *web.Response {
	userID, err := authz.AuthorID(r)
	if err != nil {
		return web.Fail(err)
	}
	a, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := markRead(r, userID, a.ID); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

// ReadAllStore marks every published announcement read for the signed-in user.
func ReadAllStore(r *web.Request) *web.Response {
	userID, err := authz.AuthorID(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := markAllRead(r, userID); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

func PinStore(r *web.Request) *web.Response {
	return pin(r, true)
}

func PinDestroy(r *web.Request) *web.Response {
	return pin(r, false)
}

func pin(r *web.Request, pinned bool) *web.Response {
	a, err := editable(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := setPinned(r, &a, pinned); err != nil {
		return web.Fail(err)
	}

	if pinned {
		i18n.Flash(r, "status", "Announcement pinned.")
	} else {
		i18n.Flash(r, "status", "Announcement unpinned.")
	}
	return web.Back()
}

// canManage lets whoever writes announcements see drafts too.
func canManage(r *web.Request) bool {
	return authz.Can(r, "announcements.create") || authz.Can(r, "announcements.update") || authz.Can(r, "announcements.delete")
}

// visible is what the viewer may read: everything live for those who manage
// announcements, otherwise what has been published.
func visible(manage bool) *model.Builder[Announcement] {
	query := model.Query[Announcement]().Scope(softdelete.Alive[Announcement])
	if !manage {
		query = query.WhereNotNull("published_at")
	}
	return query
}

func unread(query *model.Builder[Announcement], userID int64) *model.Builder[Announcement] {
	return query.WhereNotNull("published_at").
		WhereRaw("announcements.id not in (select announcement_id from announcement_reads where user_id = ?)", userID)
}

func readIDs(ctx context.Context, userID int64, announcements []Announcement) (map[int64]bool, error) {
	if len(announcements) == 0 {
		return map[int64]bool{}, nil
	}
	ids := make([]int64, len(announcements))
	for i, a := range announcements {
		ids[i] = a.ID
	}
	reads, err := model.Query[AnnouncementRead]().Where("user_id", "=", userID).WhereIn("announcement_id", ids).Get(ctx)
	if err != nil {
		return nil, err
	}
	read := make(map[int64]bool, len(reads))
	for _, row := range reads {
		read[row.AnnouncementID] = true
	}
	return read, nil
}

func mediaURLs(ctx context.Context, announcements []Announcement) (map[string]string, error) {
	bodies := make([]string, len(announcements))
	for i, a := range announcements {
		bodies[i] = a.Body
	}
	return media.PublicURLsForBody(ctx, strings.Join(bodies, "\n"))
}

// find loads the route's announcement if the viewer may see it.
func find(r *web.Request) (Announcement, error) {
	return visible(canManage(r)).FromRoute(r, "announcement")
}

// editable is find for a workspace's own announcement: copies of platform
// broadcasts change only in the platform console.
func editable(r *web.Request) (Announcement, error) {
	a, err := find(r)
	if err != nil {
		return a, err
	}
	if a.PlatformID != nil {
		return a, auth.Deny("Platform announcements can only be changed by the platform.")
	}
	return a, nil
}
