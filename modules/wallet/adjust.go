package wallet

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"app/modules/payments"
)

// AdjustInput is a platform manual credit or debit on a tenant wallet.
type AdjustInput struct {
	Kind     string // KindCredit or KindDebit
	Currency string
	// Scale is channel units per whole currency unit (default 1).
	Scale int64
	// Amount is in whole currency units; scaled like payments.ScaleAmount.
	Amount int64
	Reason string
	// Actor is who posted it (email or name); stored on the entry note.
	Actor string
	// Key overrides the posting key; empty generates platform-adjust:{uuid}.
	Key string
	// Ref overrides the entry ref; empty uses "platform-adjust".
	Ref string
}

// Adjust posts one platform-authored ledger line. Without Key, each call gets a
// new key so retries are separate postings; reason is required.
func Adjust(ctx context.Context, in AdjustInput) (bool, error) {
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return false, fmt.Errorf("wallet: adjust reason required")
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind != KindCredit && kind != KindDebit {
		return false, fmt.Errorf("wallet: adjust kind must be credit or debit")
	}
	if in.Amount <= 0 {
		return false, nil
	}
	scale := in.Scale
	if scale < 1 {
		scale = 1
	}
	minor := payments.ScaleAmount(in.Amount, scale)
	actor := strings.TrimSpace(in.Actor)
	note := reason
	if actor != "" {
		note = "Platform · " + actor + ": " + reason
	} else {
		note = "Platform: " + reason
	}
	key := strings.TrimSpace(in.Key)
	if key == "" {
		key = "platform-adjust:" + uuid.NewString()
	}
	ref := strings.TrimSpace(in.Ref)
	if ref == "" {
		ref = "platform-adjust"
	}
	p := Posting{
		Currency: in.Currency,
		Scale:    scale,
		Amount:   minor,
		Key:      key,
		Ref:      ref,
		Note:     note,
	}
	if kind == KindDebit {
		return Debit(ctx, p)
	}
	return Credit(ctx, p)
}
