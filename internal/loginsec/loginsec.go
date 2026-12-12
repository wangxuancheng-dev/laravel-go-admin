package loginsec

import (
	"context"
	"net"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/internal/features"
	"app/internal/i18n"
	"app/models"
	"app/modules/settings"
)

const (
	KeyMinPasswordLen  = "login_min_password_length"
	KeyLockoutAttempts = "login_lockout_attempts"
	KeyLockoutMinutes  = "login_lockout_minutes"
	KeySessionMaxDays  = "login_session_max_days"

	MinLockoutAttempts = 3
	MaxLockoutMinutes  = 60
	MaxSessionDays     = 90
)

type Policy struct {
	MinPasswordLength int `json:"min_password_length"`
	LockoutAttempts   int `json:"lockout_attempts"`
	LockoutMinutes    int `json:"lockout_minutes"`
	// SessionMaxDays is how long a sign-in lasts, however active it is.
	SessionMaxDays int `json:"session_max_days"`
}

func Load(ctx context.Context) Policy {
	p := Policy{MinPasswordLength: 8, LockoutAttempts: 5, LockoutMinutes: 1, SessionMaxDays: 7}
	if v, err := settings.Get(ctx, KeyMinPasswordLen, "8"); err == nil {
		if n, err := strconv.Atoi(v); err == nil && n >= 6 && n <= 128 {
			p.MinPasswordLength = n
		}
	}
	if v, err := settings.Get(ctx, KeyLockoutAttempts, "5"); err == nil {
		if n, err := strconv.Atoi(v); err == nil && n >= MinLockoutAttempts && n <= 100 {
			p.LockoutAttempts = n
		}
	}
	if v, err := settings.Get(ctx, KeyLockoutMinutes, "1"); err == nil {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= MaxLockoutMinutes {
			p.LockoutMinutes = n
		}
	}
	p.SessionMaxDays = sessionMaxDays(ctx)
	return p
}

func sessionMaxDays(ctx context.Context) int {
	v, err := settings.Get(ctx, KeySessionMaxDays, "7")
	if err != nil {
		return 7
	}
	if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= MaxSessionDays {
		return n
	}
	return 7
}

// SessionMaxAge is how long after signing in a session is signed out.
func SessionMaxAge(ctx context.Context) time.Duration {
	return time.Duration(sessionMaxDays(ctx)) * 24 * time.Hour
}

// MinLength enforces the console's configured minimum password length, on top
// of the app-wide password rule. Empty values are left to Required.
var MinLength = rule.Func(func(ctx context.Context, field validation.Field) error {
	value := field.String()
	if value == "" {
		return nil
	}
	if n := Load(ctx).MinPasswordLength; utf8.RuneCountInString(value) < n {
		return field.Fail(i18n.T(ctx, "validation.password_min", "min", strconv.Itoa(n)))
	}
	return nil
})

func LoginLimit(ctx context.Context) rate.Limit {
	p := Load(ctx)
	return rate.Per(p.LockoutAttempts, time.Duration(p.LockoutMinutes)*time.Minute)
}

// Allowed reports whether clientIP may reach the console or API. An empty
// allowlist, or one kept from a plan without the feature, leaves it open.
func Allowed(ctx context.Context, clientIP string) (bool, error) {
	if !features.Enabled(ctx, features.IPAllowlist) {
		return true, nil
	}
	rows, err := model.Query[models.IPAllowlistEntry]().OrderBy("id").Get(ctx)
	if err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return true, nil
	}
	entries := make([]string, len(rows))
	for i, row := range rows {
		entries[i] = row.CIDR
	}
	return Covers(entries, clientIP), nil
}

// Covers reports whether any entry (an IP or CIDR range) admits clientIP.
func Covers(entries []string, clientIP string) bool {
	ip := net.ParseIP(strings.TrimSpace(clientIP))
	if ip == nil {
		return false
	}
	for _, entry := range entries {
		if contains(entry, ip) {
			return true
		}
	}
	return false
}

// ValidEntry reports whether entry is an IP address or a CIDR range.
func ValidEntry(entry string) bool {
	entry = strings.TrimSpace(entry)
	if strings.Contains(entry, "/") {
		_, _, err := net.ParseCIDR(entry)
		return err == nil
	}
	return net.ParseIP(entry) != nil
}

func contains(cidr string, ip net.IP) bool {
	cidr = strings.TrimSpace(cidr)
	if cidr == "" {
		return false
	}
	if !strings.Contains(cidr, "/") {
		parsed := net.ParseIP(cidr)
		return parsed != nil && parsed.Equal(ip)
	}
	_, network, err := net.ParseCIDR(cidr)
	if err != nil {
		return false
	}
	return network.Contains(ip)
}
