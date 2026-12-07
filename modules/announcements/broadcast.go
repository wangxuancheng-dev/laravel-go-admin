package announcements

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/internal/softdelete"
	"app/internal/tenancy"
)

// Broadcast brings every ready tenant's copy of a platform announcement up to
// date: a published one is copied in (and its readers notified once), an
// edited, pinned or unpublished one is updated, and a deleted one is removed.
// Running it again is harmless.
type Broadcast struct {
	tenancy.PlatformJob
	AnnouncementID int64 `json:"announcement_id"`
}

func (Broadcast) JobName() string { return "announcements.broadcast" }

func (Broadcast) JobOptions() queue.Options {
	return queue.Options{Tries: 3, Backoff: []time.Duration{time.Minute, 10 * time.Minute}, Timeout: 30 * time.Minute}
}

func (j Broadcast) Handle(ctx context.Context) error {
	source, err := model.Query[PlatformAnnouncement]().Find(ctx, j.AnnouncementID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return tenancy.EachTenant(ctx, func(ctx context.Context) error {
		return deliver(ctx, source)
	})
}

// deliver syncs one tenant's copy. A copy the tenant deleted stays deleted.
func deliver(ctx context.Context, source PlatformAnnouncement) error {
	mirror, err := model.Query[Announcement]().Where("platform_id", "=", source.ID).First(ctx)
	switch {
	case db.IsNotFound(err):
		return createCopy(ctx, source)
	case err != nil:
		return err
	case mirror.DeletedAt != nil:
		return nil
	case source.DeletedAt != nil:
		return softdelete.Delete(ctx, &mirror)
	}
	return model.Update(ctx, &mirror, db.Values{
		"title":        source.Title,
		"body":         source.Body,
		"pinned_at":    source.PinnedAt,
		"published_at": source.PublishedAt,
	})
}

func createCopy(ctx context.Context, source PlatformAnnouncement) error {
	if source.DeletedAt != nil || source.PublishedAt == nil {
		return nil
	}
	mirror := Announcement{
		PlatformID:  &source.ID,
		Title:       source.Title,
		Body:        source.Body,
		PinnedAt:    source.PinnedAt,
		PublishedAt: source.PublishedAt,
	}
	if err := model.Create(ctx, &mirror); err != nil {
		return err
	}
	notifyPublished(ctx, mirror)
	return nil
}
