package payments

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/i18n"
	"app/internal/module"
	"app/internal/tenancy"
)

// PayoutInput is what a consumer passes to start a disbursement.
type PayoutInput struct {
	Provider       string
	Source         string
	SourceID       string
	Amount         int64
	AmountScale    int64
	Currency       string
	IdempotencyKey string
	Metadata       map[string]string
	CallbackURL    string
	Params         map[string]string
	// AfterInsert runs after the pending payout row exists and before the
	// provider is called, so callers can attach the id (wallet withdrawals)
	// before money moves on the channel.
	AfterInsert func(context.Context, Payout) error
}

// CreatePayout inserts a pending payout, asks the provider to create it, and
// stores the provider reference. A refusal comes back as an error with the
// payout failed; an unknown outcome (see module.ErrRefused) as a payout
// still processing.
func CreatePayout(ctx context.Context, in PayoutInput) (Payout, module.PaymentPayoutResult, error) {
	provider := module.PaymentProviderNamed(in.Provider)
	if provider == nil || provider.Payout == nil {
		return Payout{}, module.PaymentPayoutResult{}, fmt.Errorf("payments: provider %q has no payout", in.Provider)
	}
	if !Enabled(ctx, in.Provider) {
		return Payout{}, module.PaymentPayoutResult{}, fmt.Errorf("payments: provider %q is not configured", in.Provider)
	}
	if strings.TrimSpace(in.IdempotencyKey) == "" {
		return Payout{}, module.PaymentPayoutResult{}, fmt.Errorf("payments: idempotency key required")
	}
	if in.Amount <= 0 {
		return Payout{}, module.PaymentPayoutResult{}, fmt.Errorf("payments: payout amount must be > 0")
	}
	if in.AmountScale <= 0 {
		in.AmountScale = DefaultAmountScale(in.Provider)
	}

	meta, err := json.Marshal(in.Metadata)
	if err != nil {
		return Payout{}, module.PaymentPayoutResult{}, err
	}
	if meta == nil {
		meta = []byte("{}")
	}

	existing, err := model.Query[Payout]().Where("idempotency_key", "=", in.IdempotencyKey).First(ctx)
	if err == nil {
		if existing.Status != PayoutPending && existing.Status != PayoutProcessing {
			return existing, module.PaymentPayoutResult{}, fmt.Errorf("payments: idempotency key already finished")
		}
		// It may have reached the channel already: sending it through another
		// one could pay twice.
		if existing.Provider != in.Provider || existing.Amount != in.Amount || !sameProduct(existing.Metadata, in.Metadata) {
			return existing, module.PaymentPayoutResult{}, i18n.NewError("This payout was already started through another payout product. Use that product again, or settle the payout first.")
		}
		if in.AfterInsert != nil {
			if err := in.AfterInsert(ctx, existing); err != nil {
				return existing, module.PaymentPayoutResult{}, err
			}
		}
		if existing.Status == PayoutProcessing {
			return existing, module.PaymentPayoutResult{}, nil // already sent
		}
		return payoutPending(ctx, provider, existing, in)
	}
	if !db.IsNotFound(err) {
		return Payout{}, module.PaymentPayoutResult{}, err
	}

	payout := Payout{
		Provider:       in.Provider,
		Status:         PayoutPending,
		Source:         in.Source,
		SourceID:       in.SourceID,
		Amount:         in.Amount,
		AmountScale:    in.AmountScale,
		Currency:       strings.ToUpper(strings.TrimSpace(in.Currency)),
		Metadata:       string(meta),
		IdempotencyKey: in.IdempotencyKey,
	}
	if err := markProductUsed(ctx, in.Metadata); err != nil {
		return Payout{}, module.PaymentPayoutResult{}, err
	}
	if err := model.Create(ctx, &payout); err != nil {
		return Payout{}, module.PaymentPayoutResult{}, err
	}
	if in.AfterInsert != nil {
		if err := in.AfterInsert(ctx, payout); err != nil {
			return payout, module.PaymentPayoutResult{}, err
		}
	}
	return payoutPending(ctx, provider, payout, in)
}

func payoutPending(ctx context.Context, provider *module.PaymentProvider, payout Payout, in PayoutInput) (Payout, module.PaymentPayoutResult, error) {
	meta := decodeMeta(payout.Metadata)
	maps.Copy(meta, in.Metadata)
	result, err := provider.Payout(ctx, module.PaymentPayout{
		ID:          payout.ID,
		Provider:    payout.Provider,
		Source:      payout.Source,
		SourceID:    payout.SourceID,
		Amount:      payout.Amount,
		Currency:    payout.Currency,
		Metadata:    meta,
		CallbackURL: cmp.Or(in.CallbackURL, tenancy.HostURL(ctx, PayoutNotifyURL("", payout.Provider))),
		Params:      in.Params,
	})
	if errors.Is(err, module.ErrRefused) {
		failed, markErr := markPayoutFailed(ctx, payout, module.PaymentUpdate{Metadata: map[string]string{"error_msg": err.Error()}})
		if failed.ID == 0 {
			failed = payout
		}
		return failed, module.PaymentPayoutResult{}, errors.Join(err, markErr)
	}
	if err != nil {
		slog.WarnContext(ctx, "Payout outcome unknown; waiting for the channel.", "payout", payout.ID, "provider", payout.Provider, "error", err)
	}
	vals := db.Values{"status": PayoutProcessing, "updated_at": date.Now(ctx)}
	if result.ProviderRef != "" {
		vals["provider_ref"] = result.ProviderRef
	}
	// The callback may already have settled it: only a pending payout moves on.
	if _, err := db.Table("payouts").WhereEq("id", payout.ID).WhereEq("status", PayoutPending).Update(ctx, vals); err != nil {
		// Not an error to the caller, who would take the money back.
		slog.ErrorContext(ctx, "Payout sent but not recorded as processing.", "payout", payout.ID, "error", err)
		return payout, result, nil
	}
	if stored, err := model.Find[Payout](ctx, payout.ID); err == nil {
		payout = stored
	}
	return payout, result, nil
}
