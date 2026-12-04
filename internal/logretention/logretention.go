package logretention

import (
	"context"
	"strconv"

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

func Load(ctx context.Context) Policy {
	p := Policy{OperationDays: DefaultOperationDays, SecurityDays: DefaultSecurityDays}
	if v, err := settings.Get(ctx, KeyOperationDays, strconv.Itoa(DefaultOperationDays)); err == nil {
		if n, err := strconv.Atoi(v); err == nil && n >= 7 && n <= 3650 {
			p.OperationDays = n
		}
	}
	if v, err := settings.Get(ctx, KeySecurityDays, strconv.Itoa(DefaultSecurityDays)); err == nil {
		if n, err := strconv.Atoi(v); err == nil && n >= 30 && n <= 3650 {
			p.SecurityDays = n
		}
	}
	return p
}
