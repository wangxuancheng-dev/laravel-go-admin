package loginsec

import (
	"context"
	"net"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/rate"

	"app/models"
	"app/modules/settings"
)

const (
	KeyMinPasswordLen  = "login_min_password_length"
	KeyLockoutAttempts = "login_lockout_attempts"
	KeyLockoutMinutes  = "login_lockout_minutes"
)

type Policy struct {
	MinPasswordLength int `json:"min_password_length"`
	LockoutAttempts   int `json:"lockout_attempts"`
	LockoutMinutes    int `json:"lockout_minutes"`
}

func Load(ctx context.Context) Policy {
	p := Policy{MinPasswordLength: 8, LockoutAttempts: 5, LockoutMinutes: 1}
	if v, err := settings.Get(ctx, KeyMinPasswordLen, "8"); err == nil {
		if n, err := strconv.Atoi(v); err == nil && n >= 6 && n <= 128 {
			p.MinPasswordLength = n
		}
	}
	if v, err := settings.Get(ctx, KeyLockoutAttempts, "5"); err == nil {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 100 {
			p.LockoutAttempts = n
		}
	}
	if v, err := settings.Get(ctx, KeyLockoutMinutes, "1"); err == nil {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 60 {
			p.LockoutMinutes = n
		}
	}
	return p
}

func LoginLimit(ctx context.Context) rate.Limit {
	p := Load(ctx)
	return rate.Per(p.LockoutAttempts, time.Duration(p.LockoutMinutes)*time.Minute)
}

// Allowed reports whether clientIP may reach the console. Empty allowlist = open.
func Allowed(ctx context.Context, clientIP string) (bool, error) {
	rows, err := model.Query[models.IPAllowlistEntry]().Limit(500).Get(ctx)
	if err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return true, nil
	}
	ip := net.ParseIP(strings.TrimSpace(clientIP))
	if ip == nil {
		return false, nil
	}
	for _, row := range rows {
		if contains(row.CIDR, ip) {
			return true, nil
		}
	}
	return false, nil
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
