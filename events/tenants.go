package events

import "app/internal/i18n"

// TenantOperationFailed is published when a queued operation on a tenant,
// such as a backup or migration, fails. Platform operators are notified.
type TenantOperationFailed struct {
	OperationID int64
	TenantID    int64
	TenantCode  string
	Kind        string
	Message     i18n.Text
}
