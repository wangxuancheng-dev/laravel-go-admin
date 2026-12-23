package wallet

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
	"app/modules/media"
	"app/modules/payments"
)

const depositProofType = "wallet_deposit"
const withdrawalProofType = "wallet_withdrawal"

func init() {
	walletPage := func(int64) string { return "/wallet" }
	media.RegisterUsable(media.Usable{Type: depositProofType, Label: "Deposit requests", SourceLabel: "Deposit requests", Href: walletPage})
	media.RegisterUsable(media.Usable{Type: withdrawalProofType, Label: "Withdrawal requests", SourceLabel: "Withdrawal requests", Href: walletPage})
}

// IsCryptoCurrency reports whether code is a crypto ledger currency
// (payments.Currencies kind).
func IsCryptoCurrency(code string) bool {
	return payments.IsCryptoCurrency(code)
}

// Keep the request invisible to reviewers until its tenant-local proof usage exists.
func createWithProof[T any](ctx context.Context, row *T, rowID *int64, kind string, proof *int64) error {
	platform := tenancy.Platform(ctx)
	if proof == nil {
		// In a transaction, so a dropped connection isn't retried into a
		// second request that a reviewer could approve twice.
		return db.Transaction(platform, func(tx context.Context) error { return model.Create(tx, row) })
	}
	var usageSaved bool
	err := db.Transaction(platform, func(tx context.Context) error {
		if err := model.Create(tx, row); err != nil {
			return err
		}
		err := db.Transaction(ctx, func(tenantTx context.Context) error {
			_, err := model.Query[media.MediaFile]().Scope(softdelete.Alive[media.MediaFile]).LockForUpdate().Find(tenantTx, *proof)
			if db.IsNotFound(err) {
				return inputError("proof_media_id", "Choose an existing proof file.")
			}
			if err != nil {
				return err
			}
			return media.SyncIDs(tenantTx, kind, *rowID, fmt.Sprintf("#%d", *rowID), *proof)
		})
		usageSaved = err == nil
		return err
	})
	if err != nil && usageSaved {
		// If the platform commit failed after the tenant commit, only clear the usage
		// once we know the request didn't survive a lost commit acknowledgement.
		recoverCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		exists, checkErr := model.Query[T]().Where("id", "=", *rowID).Exists(tenancy.Platform(recoverCtx))
		if checkErr == nil && !exists {
			checkErr = media.ClearUsages(recoverCtx, kind, *rowID)
		}
		return errors.Join(err, checkErr)
	}
	return err
}

func DepositProof(r *web.Request) *web.Response {
	row, err := model.FromRoute[DepositRequest](r, "deposit")
	if err != nil {
		return web.Fail(err)
	}
	return showProof(r, row.TenantID, row.ProofMediaID)
}

func WithdrawalProof(r *web.Request) *web.Response {
	row, err := model.FromRoute[WithdrawalRequest](r, "withdrawal")
	if err != nil {
		return web.Fail(err)
	}
	return showProof(r, row.TenantID, row.ProofMediaID)
}

func showProof(r *web.Request, tenantID int64, proof *int64) *web.Response {
	id, err := r.PathInt("mediaFile")
	if err != nil || proof == nil || id != *proof {
		return web.Abort(404)
	}
	tenant, err := model.Find[models.Tenant](r, tenantID)
	if err != nil {
		return web.Fail(err)
	}
	if !tenant.IsServing() {
		return web.Abort(404)
	}
	ctx, err := tenancy.Enter(r, tenant)
	if err != nil {
		return web.Fail(err)
	}
	return media.ShowFile(r.WithContext(ctx))
}
