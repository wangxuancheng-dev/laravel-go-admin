package support

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/date"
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
	}}
}

func scheduleCloseIdle(ctx context.Context) error {
	total := 0
	count := func(ctx context.Context) error {
		n, err := closeIdle(ctx)
		total += n
		return err
	}
	if tenancy.Enabled(ctx) {
		if err := count(tenancy.AsPlatform(ctx)); err != nil {
			return err
		}
	}
	if err := tenancy.EachTenant(ctx, count); err != nil {
		return err
	}
	taskrun.Write(ctx, i18n.Key("Ended :n idle support chats.", "n", strconv.Itoa(total)))
	return nil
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
