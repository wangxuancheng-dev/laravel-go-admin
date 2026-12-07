package announcements

import (
	"context"
	"strconv"

	"app/modules/media"
)

const usableType = "announcement"

func init() {
	media.RegisterUsable(media.Usable{
		Type:        usableType,
		Label:       "Announcement",
		SourceLabel: "Announcement editor",
		Href:        func(id int64) string { return "/announcements/" + strconv.FormatInt(id, 10) + "/edit" },
	})
}

func syncAnnouncementMedia(ctx context.Context, a Announcement) error {
	return media.SyncUsages(ctx, usableType, a.ID, a.Title, a.Body)
}

func clearAnnouncementMedia(ctx context.Context, a Announcement) error {
	return media.ClearUsages(ctx, usableType, a.ID)
}
