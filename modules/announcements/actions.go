package announcements

import (
	"context"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/internal/i18n"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
	"app/notifications"
)

// Handlers go through these, so a side effect added here reaches every entry
// point. A workspace announcement and its media usages commit together, and
// the notification waits for the commit, so a failed write never tells anyone
// about a post that isn't there.

func create(ctx context.Context, authorID int64, form *Form) (Announcement, error) {
	a := Announcement{AuthorID: &authorID}
	form.fill(ctx, &a)
	err := db.Transaction(ctx, func(tx context.Context) error {
		if err := model.Create(tx, &a); err != nil {
			return err
		}
		if err := syncAnnouncementMedia(tx, a); err != nil {
			return err
		}
		if err := markRead(tx, authorID, a.ID); err != nil {
			return err
		}
		if a.PublishedAt == nil {
			return nil
		}
		return notifyAfterCommit(tx, a)
	})
	return a, err
}

func update(ctx context.Context, a *Announcement, form *Form) error {
	wasPublished := a.PublishedAt != nil
	form.fill(ctx, a)
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := model.Save(tx, a); err != nil {
			return err
		}
		if err := syncAnnouncementMedia(tx, *a); err != nil {
			return err
		}
		if wasPublished || a.PublishedAt == nil {
			return nil
		}
		return notifyAfterCommit(tx, *a)
	})
}

func trash(ctx context.Context, a *Announcement) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := clearAnnouncementMedia(tx, *a); err != nil {
			return err
		}
		return softdelete.Delete(tx, a)
	})
}

func setPinned(ctx context.Context, a *Announcement, pinned bool) error {
	return model.Update(ctx, a, db.Values{"pinned_at": stamped(a.PinnedAt, pinned, date.Now(ctx))})
}

func markRead(ctx context.Context, userID, announcementID int64) error {
	_, err := db.Table("announcement_reads").InsertOrIgnore(ctx, db.Values{
		"user_id":         userID,
		"announcement_id": announcementID,
		"read_at":         date.Now(ctx),
	})
	return err
}

func markAllRead(ctx context.Context, userID int64) error {
	items, err := unread(visible(false), userID).Get(ctx)
	if err != nil || len(items) == 0 {
		return err
	}
	now := date.Now(ctx)
	return db.Transaction(ctx, func(tx context.Context) error {
		for _, a := range items {
			if _, err := db.Table("announcement_reads").InsertOrIgnore(tx, db.Values{
				"user_id":         userID,
				"announcement_id": a.ID,
				"read_at":         now,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func createPlatform(ctx context.Context, authorID int64, form *PlatformForm) (PlatformAnnouncement, error) {
	a := PlatformAnnouncement{AuthorID: &authorID}
	form.fill(ctx, &a)
	err := db.Transaction(ctx, func(tx context.Context) error {
		if err := model.Create(tx, &a); err != nil {
			return err
		}
		if a.PublishedAt == nil {
			return nil
		}
		return broadcastAfterCommit(tx, a.ID)
	})
	return a, err
}

// The platform ones below queue a Broadcast whenever tenants hold, or should
// now hold, a copy: it was published, or still is.

func updatePlatform(ctx context.Context, a *PlatformAnnouncement, form *PlatformForm) error {
	wasPublished := a.PublishedAt != nil
	form.fill(ctx, a)
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := model.Save(tx, a); err != nil {
			return err
		}
		if !wasPublished && a.PublishedAt == nil {
			return nil
		}
		return broadcastAfterCommit(tx, a.ID)
	})
}

func trashPlatform(ctx context.Context, a *PlatformAnnouncement) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := softdelete.Delete(tx, a); err != nil {
			return err
		}
		if a.PublishedAt == nil {
			return nil
		}
		return broadcastAfterCommit(tx, a.ID)
	})
}

func setPlatformPinned(ctx context.Context, a *PlatformAnnouncement, pinned bool) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := model.Update(tx, a, db.Values{"pinned_at": stamped(a.PinnedAt, pinned, date.Now(tx))}); err != nil {
			return err
		}
		if a.PublishedAt == nil {
			return nil
		}
		return broadcastAfterCommit(tx, a.ID)
	})
}

// stamped keeps a timestamp that is already set, so pinning twice doesn't move
// an announcement, and clears it when the switch is off.
func stamped(current *time.Time, on bool, now time.Time) *time.Time {
	switch {
	case !on:
		return nil
	case current != nil:
		return current
	default:
		return &now
	}
}

func broadcastAfterCommit(tx context.Context, id int64) error {
	return db.AfterCommit(tx, func(ctx context.Context) error {
		if _, err := tenancy.Dispatch(ctx, Broadcast{AnnouncementID: id}); err != nil {
			laravel.Report(ctx, err)
		}
		return nil
	})
}

func notifyAfterCommit(tx context.Context, a Announcement) error {
	return db.AfterCommit(tx, func(ctx context.Context) error {
		notifyPublished(ctx, a)
		return nil
	})
}

// notifyPublished tells everyone who can read announcements, by their
// preferences. A failure is reported, not returned: the post is already out,
// and a retry would notify the others twice.
func notifyPublished(ctx context.Context, a Announcement) {
	err := actions.NotifyUsersWith(ctx, "announcements.view", notifications.Notice{
		Type:  models.NotifyAnnouncementPublished,
		Title: i18n.Literal(a.Title),
		Body:  i18n.Literal(excerpt(a.Body)),
		Href:  "/announcements/" + strconv.FormatInt(a.ID, 10),
	})
	if err != nil {
		laravel.Report(ctx, err)
	}
}

func excerpt(body string) string {
	text := []rune(strings.Join(strings.Fields(body), " "))
	if len(text) <= 160 {
		return string(text)
	}
	return string(text[:160]) + "…"
}
