package jobs

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions/tenants"
	"app/events"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
)

var (
	ErrTenantBusy         = errors.New("another operation on this tenant hasn't finished yet")
	ErrTenantNotSuspended = errors.New("suspend the tenant first")
)

// staleQueued frees a tenant whose queued operation never started (lost from the queue).
// staleRunning is much longer so a live worker mid-migrate/backup/delete is not
// overlapped; only a truly abandoned Running row eventually unlocks the tenant.
const (
	staleQueued  = time.Hour
	staleRunning = 24 * time.Hour
)

// StartTenantOperation records an operation on tenant and queues it. Restoring
// and deleting require a suspended tenant, and a tenant runs one operation at a time.
func StartTenantOperation(ctx context.Context, tenant models.Tenant, kind, backup string, operator *models.User) (models.TenantOperation, error) {
	return claim(ctx, tenant, kind, backup, operator, func(ctx context.Context, op models.TenantOperation) error {
		_, err := tenancy.Dispatch(ctx, RunTenantOperation{OperationID: op.ID})
		return err
	})
}

// RunTenantOperationNow records an operation on tenant and performs it in this
// process, under the same one-at-a-time rule, returning the finished record.
func RunTenantOperationNow(ctx context.Context, tenant models.Tenant, kind string, operator *models.User) (models.TenantOperation, error) {
	op, err := claim(ctx, tenant, kind, "", operator, nil)
	if err != nil {
		return op, err
	}
	if err := (RunTenantOperation{OperationID: op.ID}).Handle(tenancy.Platform(ctx)); err != nil {
		return op, err
	}
	return model.Query[models.TenantOperation]().Find(tenancy.Platform(ctx), op.ID)
}

// claim creates the operation unless the tenant is busy, and calls then, if
// any, in the same transaction.
func claim(ctx context.Context, tenant models.Tenant, kind, backup string, operator *models.User, then func(context.Context, models.TenantOperation) error) (models.TenantOperation, error) {
	if (kind == models.OperationRestore || kind == models.OperationDelete || kind == models.OperationMigrateStorage) && tenant.Status != models.TenantSuspended {
		return models.TenantOperation{}, ErrTenantNotSuspended
	}

	op := models.TenantOperation{
		TenantID:   tenant.ID,
		TenantCode: tenant.Code,
		Kind:       kind,
		Status:     models.OperationQueued,
	}
	if backup != "" {
		op.Backup = &backup
	}
	if operator != nil {
		op.OperatorID = &operator.ID
		op.OperatorName = operator.Name
	}

	err := db.Transaction(tenancy.Platform(ctx), func(ctx context.Context) error {
		busy, err := TenantBusy(ctx, tenant.ID)
		if err != nil {
			return err
		}
		if busy {
			return ErrTenantBusy
		}
		if err := model.Create(ctx, &op); err != nil {
			return err
		}
		if then == nil {
			return nil
		}
		return then(ctx, op)
	})
	return op, err
}

// TenantBusy reports whether an operation on the tenant is queued or running.
func TenantBusy(ctx context.Context, tenantID int64) (bool, error) {
	now := date.Now(ctx)
	queued, err := model.Query[models.TenantOperation]().
		Where("tenant_id", "=", tenantID).
		Where("status", "=", models.OperationQueued).
		Where("updated_at", ">", now.Add(-staleQueued)).
		Exists(ctx)
	if err != nil || queued {
		return queued, err
	}
	return model.Query[models.TenantOperation]().
		Where("tenant_id", "=", tenantID).
		Where("status", "=", models.OperationRunning).
		Where("updated_at", ">", now.Add(-staleRunning)).
		Exists(ctx)
}

// RunTenantOperation performs a queued TenantOperation and records its outcome.
type RunTenantOperation struct {
	tenancy.PlatformJob
	OperationID int64 `json:"operation_id"`
}

func (RunTenantOperation) JobOptions() queue.Options {
	return queue.Options{Queue: "slow", Timeout: 30 * time.Minute, Tries: 2, UniqueFor: 2 * time.Hour}
}

func (j RunTenantOperation) UniqueID() string {
	return strconv.FormatInt(j.OperationID, 10)
}

func (j RunTenantOperation) Handle(ctx context.Context) error {
	op, err := model.Query[models.TenantOperation]().Find(ctx, j.OperationID)
	if db.IsNotFound(err) {
		return queue.Delete()
	}
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	switch op.Status {
	case models.OperationQueued:
		if op.UpdatedAt.Before(now.Add(-staleQueued)) {
			return finishOperation(ctx, &op, models.OperationFailed, i18n.Key("Queued too long without a worker."))
		}
		n, err := db.Table("tenant_operations").
			Where("id", "=", op.ID).
			Where("status", "=", models.OperationQueued).
			Update(ctx, db.Values{"status": models.OperationRunning, "started_at": now})
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		op.Status = models.OperationRunning
	case models.OperationRunning:
		// A prior attempt claimed the row then died; don't run restore/delete twice.
		return finishOperation(ctx, &op, models.OperationFailed, i18n.Key("Worker interrupted before the operation finished."))
	default:
		return nil
	}

	message, runErr := run(ctx, &op)
	status := models.OperationSucceeded
	if runErr != nil {
		status = models.OperationFailed
		message = i18n.TextOf(runErr)
	}
	return finishOperation(ctx, &op, status, message)
}

func finishOperation(ctx context.Context, op *models.TenantOperation, status string, message i18n.Text) error {
	values := db.Values{"status": status, "finished_at": date.Now(ctx), "message": message}
	if op.Backup != nil {
		values["backup"] = *op.Backup
	}
	if err := model.Update(ctx, op, values); err != nil {
		return err
	}
	if status == models.OperationFailed {
		events.Publish(ctx, events.TenantOperationFailed{
			OperationID: op.ID, TenantID: op.TenantID, TenantCode: op.TenantCode, Kind: op.Kind, Message: message,
		})
	}
	return nil
}

func run(ctx context.Context, op *models.TenantOperation) (i18n.Text, error) {
	var none i18n.Text
	tenant, err := model.Query[models.Tenant]().Find(ctx, op.TenantID)
	if err != nil {
		return none, err
	}
	// The tenant may have been resumed while the operation sat in the queue.
	if (op.Kind == models.OperationRestore || op.Kind == models.OperationDelete || op.Kind == models.OperationMigrateStorage) && tenant.Status != models.TenantSuspended {
		return none, ErrTenantNotSuspended
	}

	switch op.Kind {
	case models.OperationMigrate:
		return i18n.Key("Migrations are up to date."), tenants.Migrate(ctx, &tenant)

	case models.OperationBackup:
		name, err := tenants.Backup(ctx, &tenant)
		op.Backup = &name
		return i18n.Key("Backup :name written.", "name", name), err

	case models.OperationRestore:
		if op.Backup == nil {
			return none, i18n.NewError("No backup to restore.")
		}
		return i18n.Key("Restored :name.", "name", *op.Backup), tenants.Restore(ctx, &tenant, *op.Backup)

	case models.OperationDelete:
		name, err := tenants.Backup(ctx, &tenant)
		if err != nil {
			return none, fmt.Errorf("final backup: %w", err)
		}
		op.Backup = &name
		if _, err := tenants.Delete(ctx, &tenant); err != nil {
			return none, err
		}
		return i18n.Key("Registration and database file removed. Final backup: :name.", "name", name), nil

	case models.OperationMigrateStorage:
		return tenants.MigrateStorage(ctx, &tenant)
	}
	return none, fmt.Errorf("unknown operation %q", op.Kind)
}
