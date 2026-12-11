package smtp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"app/internal/tenancy"
)

const serverCheckTimeout = 10 * time.Second

// platformCheck logs in to each enabled platform mail server without sending.
// With tenancy off, platform mail uses MAIL_MAILER, so there is no pool to test.
func platformCheck(ctx context.Context) (string, error) {
	if !tenancy.Enabled(ctx) {
		return "platform mail uses MAIL_MAILER", nil
	}
	platform := tenancy.Platform(ctx)
	servers, err := loadServers(platform)
	if err != nil {
		return "", err
	}
	pool := enabledServers(dedupeServers(servers))
	if len(pool) == 0 {
		return "no platform mail server saved; MAIL_MAILER is used", nil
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
		return "", err
	}

	return fmt.Sprintf("%d logged in: %s", len(pool), strings.Join(addresses, ", ")), nil
}
