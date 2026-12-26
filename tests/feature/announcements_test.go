package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
	"app/modules/announcements"
	"app/modules/media"
)

// announcementFactory makes a published workspace announcement.
var announcementFactory = factory.New(func(fake *factory.Faker) announcements.Announcement {
	return announcements.Announcement{
		Title:       fake.Sentence(),
		Body:        fake.Paragraph(),
		PublishedAt: new(time.Now()),
	}
})

func announcementPath(a announcements.Announcement) string {
	return "/admin/announcements/" + strconv.FormatInt(a.ID, 10)
}

func TestPublishingAnAnnouncementNotifiesReaders(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	editor, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	mailtest.New(client)
	as := client.ActingAs(&admin)

	as.Post("/admin/announcements", url.Values{"title": {"Draft"}, "body": {"Not yet"}}).AssertRedirect("/admin/announcements")
	client.AssertDatabaseMissing("notifications", db.Values{"type": models.NotifyAnnouncementPublished})

	as.Post("/admin/announcements", url.Values{"title": {"Maintenance"}, "body": {"Tonight"}, "published": {"1"}}).
		AssertRedirect("/admin/announcements").
		AssertFlash("status", "Announcement created.")
	posted, err := model.Query[announcements.Announcement]().Where("title", "=", "Maintenance").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("notifications", db.Values{
		"user_id": editor.ID,
		"type":    models.NotifyAnnouncementPublished,
		"title":   i18n.Literal("Maintenance"),
		"body":    i18n.Literal("Tonight"),
		"href":    strings.TrimPrefix(announcementPath(posted), "/admin"),
	})
	client.ActingAs(&editor).Get(announcementPath(posted)).
		AssertOK().
		AssertInertia("admin/announcements/Show").
		AssertProp("announcement.title", "Maintenance")
	client.AssertDatabaseHas("announcement_reads", db.Values{"user_id": editor.ID, "announcement_id": posted.ID})

	draft, err := model.Query[announcements.Announcement]().Where("title", "=", "Draft").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if draft.PublishedAt != nil || draft.AuthorID == nil || *draft.AuthorID != admin.ID {
		t.Fatalf("draft=%+v", draft)
	}
	as.Put(announcementPath(draft), url.Values{"title": {"Draft"}, "body": {"Now live"}, "published": {"1"}}).
		AssertRedirect("/admin/announcements")
	client.AssertDatabaseHas("notifications", db.Values{"user_id": editor.ID, "title": i18n.Literal("Draft")})

	as.Put(announcementPath(draft), url.Values{"title": {"Draft"}, "body": {"Edited"}, "published": {"1"}}).
		AssertRedirect("/admin/announcements")
	count, err := model.Query[models.Notification]().Where("user_id", "=", editor.ID).Where("title", "=", i18n.Literal("Draft")).Count(client.Context())
	if err != nil || count != 1 {
		t.Fatalf("count=%d err=%v", count, err)
	}
}

func TestAnnouncementsListPinnedFirstWithReadState(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	editor, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	pinned := client.Create(announcementFactory.State(func(_ *factory.Faker, a *announcements.Announcement) {
		a.Title = "Pinned"
		a.PinnedAt = a.PublishedAt
	}))
	client.Create(announcementFactory.State(func(_ *factory.Faker, a *announcements.Announcement) { a.Title = "Newest" }))
	client.Create(announcementFactory.State(func(_ *factory.Faker, a *announcements.Announcement) {
		a.Title = "Hidden draft"
		a.PublishedAt = nil
	}))
	as := client.ActingAs(&editor).From("/admin/announcements")

	as.Get("/admin/announcements").AssertOK().AssertInertia("admin/announcements/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("unread_count", 2)
			props.Count("announcements.data", 2).
				First("announcements.data", func(row *webtest.JSON) {
					row.Equals("title", "Pinned").Equals("read", false).Etc()
				})
		})

	as.Post(announcementPath(pinned)+"/read", nil).AssertRedirect("/admin/announcements")
	as.Post(announcementPath(pinned)+"/read", nil).AssertRedirect("/admin/announcements")
	client.AssertDatabaseHas("announcement_reads", db.Values{"user_id": editor.ID, "announcement_id": pinned.ID})
	reads, err := model.Query[announcements.AnnouncementRead]().Get(client.Context())
	if err != nil || len(reads) != 1 {
		t.Fatalf("reads=%d err=%v", len(reads), err)
	}

	as.Get("/admin/announcements").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("unread_count", 1)
		props.First("announcements.data", func(row *webtest.JSON) { row.Equals("read", true).Etc() })
	})
	as.Get("/admin/announcements?unread=1").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("announcements.data", 1).First("announcements.data", func(row *webtest.JSON) {
			row.Equals("title", "Newest").Etc()
		})
	})

	as.Post("/admin/announcements/read-all", nil).AssertRedirect("/admin/announcements")
	as.Get("/admin/announcements").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("unread_count", 0)
	})
}

func TestManagersSeeDraftsAndPinAnnouncements(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	draft := client.Create(announcementFactory.State(func(_ *factory.Faker, a *announcements.Announcement) { a.PublishedAt = nil }))
	as := client.ActingAs(&admin).From("/admin/announcements")

	as.Get("/admin/announcements").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("announcements.data", 1).Equals("unread_count", 0)
	})

	platformID := int64(42)
	client.Create(announcementFactory.State(func(_ *factory.Faker, a *announcements.Announcement) {
		a.Title = "From platform"
		a.PlatformID = &platformID
	}))
	as.Get("/admin/announcements?status=draft").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("announcements.data", 1).First("announcements.data", func(row *webtest.JSON) {
			row.Equals("id", draft.ID).Etc()
		})
	})
	as.Get("/admin/announcements?source=platform").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("announcements.data", 1).First("announcements.data", func(row *webtest.JSON) {
			row.Equals("title", "From platform").Etc()
		})
	})
	as.Get("/admin/announcements?source=workspace").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("announcements.data", 1).First("announcements.data", func(row *webtest.JSON) {
			row.Equals("id", draft.ID).Etc()
		})
	})

	as.Post(announcementPath(draft)+"/pin", nil).AssertRedirect("/admin/announcements").AssertFlash("status", "Announcement pinned.")
	pinned, err := model.Query[announcements.Announcement]().Find(client.Context(), draft.ID)
	if err != nil || pinned.PinnedAt == nil {
		t.Fatalf("pinned=%+v err=%v", pinned, err)
	}

	as.Delete(announcementPath(draft)+"/pin").AssertRedirect("/admin/announcements").AssertFlash("status", "Announcement unpinned.")
	unpinned, err := model.Query[announcements.Announcement]().Find(client.Context(), draft.ID)
	if err != nil || unpinned.PinnedAt != nil {
		t.Fatalf("unpinned=%+v err=%v", unpinned, err)
	}
}

func TestReadersCannotWriteAnnouncements(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	editor, err := model.Query[models.User]().Where("email", "=", "demo@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	a := client.Create(announcementFactory)
	as := client.ActingAs(&editor)

	as.Get("/admin/announcements").AssertOK()
	as.Get("/admin/announcements/create").AssertForbidden()
	as.Post("/admin/announcements", url.Values{"title": {"x"}, "body": {"y"}}).AssertForbidden()
	as.Put(announcementPath(a), url.Values{"title": {"x"}, "body": {"y"}}).AssertForbidden()
	as.Post(announcementPath(a)+"/pin", nil).AssertForbidden()
	as.Delete(announcementPath(a)).AssertForbidden()
}

func TestAnnouncementNeedsTitleAndBody(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")

	client.ActingAs(&admin).Post("/admin/announcements", url.Values{"body": {"No title"}}).AssertInvalid("title")
	client.ActingAs(&admin).Post("/admin/announcements", url.Values{"title": {"No body"}}).AssertInvalid("body")
}

func TestAnnouncementsTrackMediaUsages(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	as.Upload("/admin/media", url.Values{"source": {"announcement"}}, webtest.File{Field: "file", Name: "banner.png", Content: pngBytes}).
		AssertRedirect("/admin/media")
	file, err := model.Query[media.MediaFile]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if file.Source != "announcement" {
		t.Fatalf("source=%q", file.Source)
	}

	as.Post("/admin/announcements", url.Values{"title": {"With banner"}, "body": {"![banner](" + media.Ref(file.ID) + ")"}}).
		AssertRedirect("/admin/announcements")
	a, err := model.Query[announcements.Announcement]().Where("title", "=", "With banner").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	usage := db.Values{"media_file_id": file.ID, "usable_type": "announcement", "usable_id": a.ID, "label": "With banner"}
	client.AssertDatabaseHas("media_usages", usage)

	as.Put(announcementPath(a), url.Values{"title": {"With banner"}, "body": {"No image now."}}).AssertRedirect("/admin/announcements")
	client.AssertDatabaseMissing("media_usages", db.Values{"media_file_id": file.ID})

	as.Put(announcementPath(a), url.Values{"title": {"With banner"}, "body": {"![banner](" + media.Ref(file.ID) + ")"}}).
		AssertRedirect("/admin/announcements")
	client.AssertDatabaseHas("media_usages", usage)

	as.Delete(announcementPath(a)).AssertRedirect("/admin/announcements").AssertFlash("status", "Announcement deleted.")
	client.AssertDatabaseMissing("media_usages", db.Values{"media_file_id": file.ID})
	client.AssertDatabaseMissing("announcements", db.Values{"id": a.ID, "deleted_at": nil})
}

func TestPlatformAnnouncementsReachEveryTenant(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	mailtest.New(client)
	queued := queuetest.New(client, queuetest.Only(announcements.Broadcast{}))
	platform := client.ActingAs(&admin)

	platform.Post(platformURL+"/platform/announcements", url.Values{"title": {"Heads up"}, "body": {"Downtime"}}).
		AssertRedirect("/platform/announcements")
	queued.AssertNothingPushed()

	source, err := model.Query[announcements.PlatformAnnouncement]().Where("title", "=", "Heads up").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := platformURL + "/platform/announcements/" + strconv.FormatInt(source.ID, 10)
	platform.Put(path, url.Values{"title": {"Heads up"}, "body": {"Downtime"}, "published": {"1"}}).
		AssertRedirect("/platform/announcements")
	queued.AssertPushed(func(job queuetest.Job[announcements.Broadcast]) bool { return job.Job.AnnouncementID == source.ID })

	acme, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	broadcast := announcements.Broadcast{AnnouncementID: source.ID}
	queuetest.Attempt(t, client.Context(), broadcast).AssertSucceeded()
	queuetest.Attempt(t, client.Context(), broadcast).AssertSucceeded()

	copies, err := model.Query[announcements.Announcement]().Where("platform_id", "=", source.ID).Get(acme)
	if err != nil || len(copies) != 1 {
		t.Fatalf("copies=%d err=%v", len(copies), err)
	}
	mirror := copies[0]
	if mirror.Title != "Heads up" || mirror.PublishedAt == nil || mirror.AuthorID != nil {
		t.Fatalf("copy=%+v", mirror)
	}
	notified, err := model.Query[models.Notification]().Where("type", "=", models.NotifyAnnouncementPublished).Count(acme)
	if err != nil || notified != 1 {
		t.Fatalf("notified=%d err=%v", notified, err)
	}

	owner := acmeOwner(t, client)
	owner.Get(acmeURL + "/admin/announcements").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("announcements.data", 1).First("announcements.data", func(row *webtest.JSON) {
			row.Equals("title", "Heads up").Etc()
		})
	})
	copyPath := acmeURL + "/admin/announcements/" + strconv.FormatInt(mirror.ID, 10)
	owner.Put(copyPath, url.Values{"title": {"Mine now"}, "body": {"x"}}).AssertForbidden()
	owner.Get(copyPath + "/edit").AssertForbidden()

	platform.Put(path, url.Values{"title": {"Updated"}, "body": {"Downtime moved"}, "published": {"1"}, "pinned": {"1"}}).
		AssertRedirect("/platform/announcements")
	queuetest.Attempt(t, client.Context(), broadcast).AssertSucceeded()
	updated, err := model.Query[announcements.Announcement]().Find(acme, mirror.ID)
	if err != nil || updated.Title != "Updated" || updated.PinnedAt == nil {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
	notified, _ = model.Query[models.Notification]().Where("type", "=", models.NotifyAnnouncementPublished).Count(acme)
	if notified != 1 {
		t.Fatalf("an edit notified again: %d", notified)
	}

	platform.Delete(path).AssertRedirect("/platform/announcements")
	queuetest.Attempt(t, client.Context(), broadcast).AssertSucceeded()
	gone, err := model.Query[announcements.Announcement]().Find(acme, mirror.ID)
	if err != nil || gone.DeletedAt == nil {
		t.Fatalf("gone=%+v err=%v", gone, err)
	}
}

func TestATenantCanDeleteItsCopyOfAPlatformAnnouncement(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	tenant := provisionAcme(t, client)
	mailtest.New(client)
	queuetest.New(client, queuetest.Only(announcements.Broadcast{}))

	published := time.Now()
	source := announcements.PlatformAnnouncement{Title: "Broadcast", Body: "Hello", AuthorID: &admin.ID, PublishedAt: &published}
	if err := model.Create(client.Context(), &source); err != nil {
		t.Fatal(err)
	}
	broadcast := announcements.Broadcast{AnnouncementID: source.ID}
	queuetest.Attempt(t, client.Context(), broadcast).AssertSucceeded()

	acme, err := tenancy.Enter(client.Context(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	mirror, err := model.Query[announcements.Announcement]().Where("platform_id", "=", source.ID).First(acme)
	if err != nil {
		t.Fatal(err)
	}
	acmeOwner(t, client).Delete(acmeURL + "/admin/announcements/" + strconv.FormatInt(mirror.ID, 10)).
		AssertRedirect("/admin/announcements")

	queuetest.Attempt(t, client.Context(), broadcast).AssertSucceeded()
	count, err := model.Query[announcements.Announcement]().Where("platform_id", "=", source.ID).WhereNull("deleted_at").Count(acme)
	if err != nil || count != 0 {
		t.Fatalf("a deleted copy came back: %d err=%v", count, err)
	}
	total, err := model.Query[announcements.Announcement]().Count(acme)
	if err != nil || total != 1 {
		t.Fatalf("total=%d err=%v", total, err)
	}
}

func TestPlatformAnnouncementBodiesCannotUseMediaRefs(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)

	client.ActingAs(&admin).Post(platformURL+"/platform/announcements", url.Values{
		"title": {"Image"}, "body": {"![x](media:1)"},
	}).AssertInvalid("body")
}
