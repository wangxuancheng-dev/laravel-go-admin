package loginsec

import (
	"context"
	"net"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/lang"

	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/internal/features"
	"app/internal/tenancy"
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

// SessionGrace is how long past SessionMaxAge a session still works, for its
// user to finish what they are doing before signing in again.
const SessionGrace = 30 * time.Minute

// IntendedKey is the session key auth.Authenticate keeps the page a guest was
// headed for under, and auth.RedirectIntended reads it from.
const IntendedKey = "url.intended"

// SessionMaxAge is how long after signing in the user must sign in again.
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
		return field.Fail(lang.Get(ctx, "The password must be at least :min characters.", "min", strconv.Itoa(n)))
	}
	return nil
})

func LoginLimit(ctx context.Context) rate.Limit {
	p := Load(ctx)
	return rate.Per(p.LockoutAttempts, time.Duration(p.LockoutMinutes)*time.Minute)
}

// AccountLimit caps failed sign-ins to one address from every IP together, so
// rotating addresses doesn't reset the count. It is looser than LoginLimit so
// a stranger can't keep the owner out for long.
var AccountLimit = rate.Per(20, time.Hour)

// Throttle counts failed sign-ins for one address: per address and IP (the
// workspace's lockout policy) and per address alone (AccountLimit). Prefix
// separates sign-in kinds that keep their own counts, such as members.
type Throttle struct {
	Prefix string
	Email  string
	IP     string // r.IPNetwork(), so an IPv6 /64 counts as one client
}

func (t Throttle) email() string { return strings.ToLower(strings.TrimSpace(t.Email)) }

// Check returns a *rate.TooManyAttemptsError while either count is used up.
func (t Throttle) Check(ctx context.Context) error {
	pair := tenancy.Key(ctx, t.Prefix+":"+t.email()+"|"+t.IP)
	if _, err := rate.Check(ctx, pair, LoginLimit(ctx)); err != nil {
		return err
	}
	account := tenancy.Key(ctx, t.Prefix+"-account:"+t.email())
	_, err := rate.Check(ctx, account, AccountLimit)
	return err
}

// Failed records a wrong password.
func (t Throttle) Failed(ctx context.Context) {
	pair := tenancy.Key(ctx, t.Prefix+":"+t.email()+"|"+t.IP)
	_ = rate.Hit(ctx, pair, LoginLimit(ctx))
	account := tenancy.Key(ctx, t.Prefix+"-account:"+t.email())
	_ = rate.Hit(ctx, account, AccountLimit)
}

// Succeeded clears both counts: the owner has proved the password.
func (t Throttle) Succeeded(ctx context.Context) {
	pair := tenancy.Key(ctx, t.Prefix+":"+t.email()+"|"+t.IP)
	_ = rate.Clear(ctx, pair)
	account := tenancy.Key(ctx, t.Prefix+"-account:"+t.email())
	_ = rate.Clear(ctx, account)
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
