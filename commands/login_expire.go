package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/loginsec"
	"app/internal/module"
	"app/internal/tenancy"
)

// LoginExpire makes this machine's console sign-ins look old, to see the
// prompt to sign in again, its countdown and the sign-out without waiting days.
type LoginExpire struct {
	minutes int
}

func (*LoginExpire) Name() string { return "login:expire" }
func (*LoginExpire) Description() string {
	return "Bring console sign-ins close to their end, to try the sign-in-again prompt (local only)"
}

func (c *LoginExpire) Flags(flags *flag.FlagSet) {
	flags.IntVar(&c.minutes, "minutes", int(loginsec.SessionGrace/time.Minute),
		"Minutes left until the sign-out; the prompt shows for the last 30")
}

// Stored sessions nest dotted keys: auth.signed_in_at, and tenancy.console,
// which tenancy.Binding names.
var (
	signedInAt = regexp.MustCompile(`("signed_in_at":)\d+`)
	signedInTo = regexp.MustCompile(`"tenancy":\{"console":"([^"]*)"`)
)

func (c *LoginExpire) Run(ctx context.Context, out *console.Console) error {
	cfg := config.From(ctx)
	if cfg.App.Env != config.Local {
		return errors.New("login:expire only runs with APP_ENV=local")
	}
	if cfg.Session.Driver != "database" || cfg.Session.Encrypt {
		return errors.New("login:expire needs SESSION_DRIVER=database and SESSION_ENCRYPT=false")
	}

	// Each workspace sets how long its sign-ins last.
	maxAge := map[string]time.Duration{string(module.Platform): loginsec.SessionMaxAge(tenancy.AsPlatform(ctx))}
	if err := tenancy.EachTenant(ctx, func(ctx context.Context) error {
		console := string(module.Tenant)
		if tenant := tenancy.From(ctx).Tenant; tenant != nil {
			console = fmt.Sprintf("tenant:%d", tenant.ID)
		}
		maxAge[console] = loginsec.SessionMaxAge(ctx)
		return nil
	}); err != nil {
		return err
	}
	rows, err := db.Table(cfg.Session.Table).Select("id", "payload").Get[struct{ ID, Payload string }](ctx)
	if err != nil {
		return err
	}
	changed := 0
	for _, row := range rows {
		console := signedInTo.FindStringSubmatch(row.Payload)
		if console == nil || maxAge[console[1]] == 0 {
			continue
		}
		at := date.Now(ctx).Add(time.Duration(c.minutes)*time.Minute - maxAge[console[1]] - loginsec.SessionGrace)
		payload := signedInAt.ReplaceAllString(row.Payload, "${1}"+strconv.FormatInt(at.Unix(), 10))
		if payload == row.Payload {
			continue
		}
		if _, err := db.Table(cfg.Session.Table).Where("id", "=", row.ID).Update(ctx, db.Values{"payload": payload}); err != nil {
			return err
		}
		changed++
	}
	out.Info(fmt.Sprintf("%d sign-ins now end in %d min. Refresh the console page.", changed, c.minutes))
	return nil
}
