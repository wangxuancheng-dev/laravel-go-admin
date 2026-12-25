package support

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schedule"

	"app/internal/i18n"
	"app/internal/module"
	"app/internal/taskrun"
	"app/internal/tenancy"
)

func scheduledTasks() []module.ScheduledTask {
	return []module.ScheduledTask{{
		Name: "close-idle-support-chats", Expression: "Every five minutes", Scope: module.TaskScopeTenants,
		Description: "Ends support chats nobody has written in for the idle time Settings set, on the platform and in each tenant.",
		Run:         scheduleCloseIdle, Every: (*schedule.Task).EveryFiveMinutes,
	}, {
		Name: "purge-support-files", Expression: "Daily", Scope: module.TaskScopeTenants,
		Description: "Deletes the files of support chats that ended longer ago than Settings keep them, on the platform and in each tenant.",
		Run:         schedulePurgeFiles, Every: (*schedule.Task).Daily,
	}, {
		Name: "purge-support-chats", Expression: "Daily", Scope: module.TaskScopeTenants,
		Description: "Deletes support chats, with their messages and files, that ended longer ago than Settings keep them, on the platform and in each tenant.",
		Run:         schedulePurgeChats, Every: (*schedule.Task).Daily,
	}}
}

// eachConsole runs task on the platform and in each tenant, totalling what
// it counts.
func eachConsole(ctx context.Context, task func(context.Context) (int, error)) (int, error) {
	total := 0
	count := func(ctx context.Context) error {
		n, err := task(ctx)
		total += n
		return err
	}
	if tenancy.Enabled(ctx) {
		if err := count(tenancy.AsPlatform(ctx)); err != nil {
			return total, err
		}
	}
	err := tenancy.EachTenant(ctx, count)
	return total, err
}

func scheduleCloseIdle(ctx context.Context) error {
	total, err := eachConsole(ctx, closeIdle)
	if err != nil {
		return err
	}
	taskrun.Write(ctx, i18n.Key("Ended :n idle support chats.", "n", strconv.Itoa(total)))
	return nil
}

func schedulePurgeFiles(ctx context.Context) error {
	total, err := eachConsole(ctx, purgeFiles)
	if err != nil {
		return err
	}
	taskrun.Write(ctx, i18n.Key("Deleted :n support chat files.", "n", strconv.Itoa(total)))
	return nil
}

func schedulePurgeChats(ctx context.Context) error {
	total, err := eachConsole(ctx, purgeChats)
	if err != nil {
		return err
	}
	taskrun.Write(ctx, i18n.Key("Deleted :n support chats.", "n", strconv.Itoa(total)))
	return nil
}

// purgeChats deletes the chats that ended more than Settings' ChatDays ago,
// their files first; the database drops their messages with them.
func purgeChats(ctx context.Context) (int, error) {
	s, err := storedSettings(ctx)
	if err != nil || s.ChatDays == 0 {
		return 0, err
	}
	ended, err := model.Query[Conversation]().WhereEq("status", StatusClosed).
		WhereLt("closed_at", date.Now(ctx).AddDate(0, 0, -s.ChatDays)).Limit(500).Pluck[int64](ctx, "id")
	if err != nil || len(ended) == 0 {
		return 0, err
	}
	files, err := model.Query[Message]().WhereNotNull("attachment_path").WhereIn("conversation_id", ended).Get(ctx)
	if err != nil {
		return 0, err
	}
	disk := tenancy.PrivateDisk(ctx)
	for _, f := range files {
		if err := disk.Delete(ctx, *f.AttachmentPath); err != nil {
			return 0, err
		}
	}
	n, err := model.Query[Conversation]().WhereIn("id", ended).Delete(ctx)
	return int(n), err
}

// purgeFiles deletes the files of chats that ended more than Settings'
// FileDays ago, keeping each message's file name so the chat still shows
// one was sent.
func purgeFiles(ctx context.Context) (int, error) {
	s, err := storedSettings(ctx)
	if err != nil || s.FileDays == 0 {
		return 0, err
	}
	ended := db.Table("support_conversations").Select("id").WhereEq("status", StatusClosed).
		WhereLt("closed_at", date.Now(ctx).AddDate(0, 0, -s.FileDays))
	files, err := model.Query[Message]().WhereNotNull("attachment_path").WhereIn("conversation_id", ended).Limit(1000).Get(ctx)
	if err != nil {
		return 0, err
	}
	disk := tenancy.PrivateDisk(ctx)
	for i := range files {
		if err := disk.Delete(ctx, *files[i].AttachmentPath); err != nil {
			return i, err
		}
		if err := model.Update(ctx, &files[i], db.Values{"attachment_path": nil, "attachment_type": nil}); err != nil {
			return i, err
		}
	}
	return len(files), nil
}

// closeIdle ends the open chats with no message for Settings' idle time.
func closeIdle(ctx context.Context) (int, error) {
	s, err := loadSettings(ctx)
	if err != nil || s.IdleMinutes == 0 {
		return 0, err
	}
	cutoff := date.Now(ctx).Add(-time.Duration(s.IdleMinutes) * time.Minute)
	idle, err := model.Query[Conversation]().WhereEq("status", StatusOpen).
		WhereLt("last_message_at", cutoff).Limit(500).Get(ctx)
	if err != nil {
		return 0, err
	}
	for i := range idle {
		why := i18n.Key("The chat ended after :minutes minutes without a message.", "minutes", strconv.Itoa(s.IdleMinutes))
		if err := closeConversation(ctx, &idle[i], why); err != nil {
			return i, err
		}
	}
	return len(idle), nil
}
