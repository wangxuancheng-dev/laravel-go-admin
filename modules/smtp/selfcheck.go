package smtp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"app/internal/i18n"
	"app/internal/tenancy"
)

const serverCheckTimeout = 10 * time.Second

// platformCheck logs in to each enabled platform mail server without sending.
// With tenancy off, platform mail uses MAIL_MAILER, so there is no pool to test.
func platformCheck(ctx context.Context) (i18n.Text, error) {
	var none i18n.Text
	if !tenancy.Enabled(ctx) {
		return i18n.Key("platform mail uses MAIL_MAILER"), nil
	}
	platform := tenancy.Platform(ctx)
	servers, err := loadServers(platform)
	if err != nil {
		return none, err
	}
	pool := enabledServers(dedupeServers(servers))
	if len(pool) == 0 {
		return i18n.Key("no platform mail server saved; MAIL_MAILER is used"), nil
	}

	var errs []error
	addresses := make([]string, 0, len(pool))
	for _, server := range pool {
		addresses = append(addresses, fmt.Sprintf("%s:%d", server.Host, server.Port))
		checkCtx, cancel := context.WithTimeout(platform, serverCheckTimeout)
		errs = append(errs, server.Transport(platform).Check(checkCtx))
		cancel()
	}
	if err := errors.Join(errs...); err != nil {
		return none, err
	}

	return i18n.Key(":count logged in: :hosts", "count", fmt.Sprintf("%d", len(pool)), "hosts", strings.Join(addresses, ", ")), nil
}
