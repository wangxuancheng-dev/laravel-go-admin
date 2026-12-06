package logretention

import (
	"context"
	"strconv"

	"app/internal/quota"
	"app/modules/settings"
)

const (
	KeyOperationDays = "log_retention_operation_days"
	KeySecurityDays  = "log_retention_security_days"

	DefaultOperationDays = 90
	DefaultSecurityDays  = 365
)

type Policy struct {
	OperationDays int `json:"operation_days"`
	SecurityDays  int `json:"security_days"`
}

const (
	MinOperationDays = 7
	MinSecurityDays  = 30
	maxDays          = 3650
)

// Load returns the stored policy, capped at MaxDays.
func Load(ctx context.Context) Policy {
	p := Policy{OperationDays: DefaultOperationDays, SecurityDays: DefaultSecurityDays}
	if v, err := settings.Get(ctx, KeyOperationDays, strconv.Itoa(DefaultOperationDays)); err == nil {
		if n, err := strconv.Atoi(v); err == nil && n >= MinOperationDays && n <= maxDays {
			p.OperationDays = n
		}
	}
	if v, err := settings.Get(ctx, KeySecurityDays, strconv.Itoa(DefaultSecurityDays)); err == nil {
		if n, err := strconv.Atoi(v); err == nil && n >= MinSecurityDays && n <= maxDays {
			p.SecurityDays = n
		}
	}
	limit := MaxDays(ctx)
	p.OperationDays = min(p.OperationDays, limit)
	p.SecurityDays = min(p.SecurityDays, limit)
	return p
}

// MaxDays is the longest the current tenant's plan keeps logs, never below
// MinSecurityDays so both minimums stay reachable.
func MaxDays(ctx context.Context) int {
	limit := quota.Current(ctx)[quota.LogDays]
	if limit <= 0 || limit > maxDays {
		return maxDays
	}
	return max(limit, MinSecurityDays)
}
