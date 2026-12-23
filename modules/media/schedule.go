package media

import (
	"context"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/schedule"

	"app/internal/i18n"
	"app/internal/module"
	"app/internal/taskrun"
	"app/internal/tenancy"
)

func scheduledTasks() []module.ScheduledTask {
	return []module.ScheduledTask{
		{
			Name: "prune-abandoned-media-chunks", Expression: "Hourly", Scope: module.TaskScopeTenants,
			Description: "Deletes incomplete media upload chunks left behind by abandoned uploads.",
			Run:         schedulePruneAbandonedChunks, Every: (*schedule.Task).Hourly,
		},
		{
			Name: "purge-media-trash", Expression: "Daily", Scope: module.TaskScopeTenants,
			Description: "Permanently deletes media that has stayed in the trash past retention.",
			Run:         schedulePurgeTrash, Every: (*schedule.Task).Daily,
		},
		{
			Name: "prune-orphan-media", Expression: "Daily", Scope: module.TaskScopeTenants,
			Description: "Deletes stored media objects that no file or size variant row points to.",
			Run:         schedulePruneOrphanObjects, Every: (*schedule.Task).Daily,
		},
		{
			Name: "prune-media-share-copies", Expression: "Daily", Scope: module.TaskScopeTenants,
			Description: "Deletes the stamped copies made for media share links that have ended.",
			Run:         schedulePruneSharedCopies, Every: (*schedule.Task).Daily,
		},
	}
}

func schedulePruneAbandonedChunks(ctx context.Context) error {
	return eachLibrary(ctx, i18n.Key("abandoned media chunks"), PruneAbandonedChunks)
}

func schedulePurgeTrash(ctx context.Context) error {
	return eachLibrary(ctx, i18n.Key("trashed media"), PurgeTrash)
}

func schedulePruneOrphanObjects(ctx context.Context) error {
	return eachLibrary(ctx, i18n.Key("orphan media objects"), PruneOrphanObjects)
}

func schedulePruneSharedCopies(ctx context.Context) error {
	return eachLibrary(ctx, i18n.Key("media share copies"), PruneSharedCopies)
}

func eachLibrary(ctx context.Context, label i18n.Text, task func(context.Context) (int, error)) error {
	if !tenancy.Enabled(ctx) {
		n, err := task(ctx)
		if err != nil {
			return err
		}
		taskrun.Write(ctx, i18n.Key("Removed :n :what.", "n", strconv.Itoa(n)).With("what", label))
		return nil
	}
	total, count := 0, 0
	err := tenancy.EachTenant(ctx, func(ctx context.Context) error {
		started := date.Now(ctx)
		tenant := *tenancy.From(ctx).Tenant
		n, err := task(ctx)
		taskrun.NoteTenant(ctx, tenant, started, date.Now(ctx), err, i18n.Key("Removed :n :what.", "n", strconv.Itoa(n)).With("what", label))
		if err != nil {
			return err
		}
		count++
		total += n
		return nil
	})
	if err != nil {
		return err
	}
	taskrun.Write(ctx, i18n.Key("Removed :n :what across :tenants tenants.", "n", strconv.Itoa(total), "tenants", strconv.Itoa(count)).With("what", label))
	return nil
}
