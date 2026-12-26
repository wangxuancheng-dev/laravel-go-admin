package payments

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/module"
)

// ReconcileResult counts what one reconcile pass did.
type ReconcileResult struct {
	Checked int `json:"checked"`
	Updated int `json:"updated"`
	Failed  int `json:"failed"`
}

// ReconcilePending asks each channel about collects still pending after
// olderThan (a callback that never arrived) and applies a paid or failed answer
// through the same idempotent path as the callback.
func ReconcilePending(ctx context.Context, olderThan time.Duration, limit int) (ReconcileResult, error) {
	var result ReconcileResult
	if limit <= 0 {
		limit = 100
	}
	now := date.Now(ctx)
	rows, err := model.Query[Payment]().
		Where("status", "=", StatusPending).
		Where("created_at", "<=", now.Add(-olderThan)).
		Where("created_at", ">", now.Add(-reconcileWindow)).
		WhereIn("provider", providersWith(func(p module.PaymentProvider) bool { return p.Query != nil })).
		OrderBy("updated_at").OrderBy("id").
		Limit(limit).
		Get(ctx)
	if err != nil {
		return result, err
	}
	for _, payment := range rows {
		provider := module.PaymentProviderNamed(payment.Provider)
		result.Checked++
		if err := markChecked(ctx, "payments", payment.ID); err != nil {
			return result, err
		}
		ref := ""
		if payment.ProviderRef != nil {
			ref = *payment.ProviderRef
		}
		answer, err := provider.Query(ctx, module.PaymentQuery{PaymentID: payment.ID, ProviderRef: ref})
		if err != nil {
			result.Failed++
			continue
		}
		if answer.Status != StatusPaid && answer.Status != StatusFailed {
			continue
		}
		update := module.PaymentUpdate{
			PaymentID: payment.ID, Provider: payment.Provider, ProviderRef: answer.ProviderRef,
			Status: answer.Status,
		}
		if answer.PaidAmount > 0 {
			update.PaidAmount = answer.PaidAmount
			update.Metadata = map[string]string{"paid_amount": fmt.Sprint(answer.PaidAmount)}
		} else if answer.Amount > 0 {
			update.PaidAmount = answer.Amount
		}
		if _, err := ApplyUpdate(ctx, update); err != nil {
			result.Failed++
			continue
		}
		result.Updated++
	}
	return result, nil
}

// ReconcilePayouts asks each channel about payouts unsettled for olderThan,
// like ReconcilePending. It never gives up on one: the money is still held.
func ReconcilePayouts(ctx context.Context, olderThan time.Duration, limit int) (ReconcileResult, error) {
	var result ReconcileResult
	rows, err := model.Query[Payout]().
		WhereIn("status", []string{PayoutPending, PayoutProcessing}).
		Where("created_at", "<=", date.Now(ctx).Add(-olderThan)).
		WhereIn("provider", providersWith(func(p module.PaymentProvider) bool { return p.PayoutQuery != nil })).
		OrderBy("updated_at").OrderBy("id").
		Limit(limit).
		Get(ctx)
	if err != nil {
		return result, err
	}
	for _, payout := range rows {
		result.Checked++
		if err := markChecked(ctx, "payouts", payout.ID); err != nil {
			return result, err
		}
		query := module.PaymentQuery{PaymentID: payout.ID}
		if payout.ProviderRef != nil {
			query.ProviderRef = *payout.ProviderRef
		}
		answer, err := module.PaymentProviderNamed(payout.Provider).PayoutQuery(ctx, query)
		if err != nil {
			result.Failed++
			continue
		}
		if answer.Status != PayoutSucceed && answer.Status != PayoutFailed {
			continue
		}
		if _, err := ApplyPayoutUpdate(ctx, module.PaymentUpdate{
			PaymentID: payout.ID, Provider: payout.Provider, ProviderRef: answer.ProviderRef, Status: answer.Status,
		}); err != nil {
			result.Failed++
			continue
		}
		result.Updated++
	}
	return result, nil
}

// ReconcileRefunds sends the channel refunds pending for olderThan again, which
// answers with what became of them: a lost answer or callback would otherwise
// leave them pending.
func ReconcileRefunds(ctx context.Context, olderThan time.Duration, limit int) (ReconcileResult, error) {
	var result ReconcileResult
	now := date.Now(ctx)
	rows, err := model.Query[Refund]().
		Where("status", "=", RefundPending).
		Where("mode", "=", RefundModeProvider).
		Where("created_at", "<=", now.Add(-olderThan)).
		Where("created_at", ">", now.Add(-reconcileWindow)).
		OrderBy("updated_at").OrderBy("id").
		Limit(limit).
		Get(ctx)
	if err != nil {
		return result, err
	}
	for _, refund := range rows {
		result.Checked++
		if err := markChecked(ctx, "payment_refunds", refund.ID); err != nil {
			return result, err
		}
		payment, err := model.Find[Payment](ctx, refund.PaymentID)
		if err != nil {
			return result, err
		}
		provider := module.PaymentProviderNamed(payment.Provider)
		if provider == nil || provider.Refund == nil {
			result.Failed++
			continue
		}
		answer, err := sendRefund(ctx, provider, payment, refund)
		update := module.PaymentRefundUpdate{ProviderRef: answer.ProviderRef, Status: answer.Status}
		// Refusing a refund the channel had accepted says nothing about it.
		if errors.Is(err, module.ErrRefused) && refund.unanswered() {
			update.Status, update.Error = RefundFailed, err.Error()
		} else if err != nil {
			result.Failed++
			continue
		}
		if update.Status == RefundPending {
			if refund.unanswered() {
				vals := db.Values{"error": ""}
				if answer.ProviderRef != "" {
					vals["provider_ref"] = answer.ProviderRef
				}
				if err := model.Update(ctx, &refund, vals); err != nil {
					return result, err
				}
			}
			continue
		}
		if _, err := settleRefund(ctx, payment, refund, update); err != nil {
			result.Failed++
			continue
		}
		result.Updated++
	}
	return result, nil
}

// unanswered reports whether the channel never accepted the pending refund.
func (r Refund) unanswered() bool { return r.Error != "" || r.ProviderRef == nil }

// reconcileWindow is how long after it was made a payment or refund is still
// asked about: no channel keeps an unpaid order open that long, and PayPal
// forgets which refunds are repeats after 45 days.
const reconcileWindow = 30 * 24 * time.Hour

// markChecked sends the row to the back of the line, so orders nobody will
// ever pay can't keep newer ones from being asked about.
func markChecked(ctx context.Context, table string, id int64) error {
	_, err := db.Table(table).WhereEq("id", id).Update(ctx, db.Values{"updated_at": date.Now(ctx)})
	return err
}

func providersWith(can func(module.PaymentProvider) bool) []string {
	names := []string{}
	for _, p := range module.PaymentProviders() {
		if can(p) {
			names = append(names, p.Name)
		}
	}
	return names
}

// Statement returns the provider's own list of orders in a window, for
// channels that publish one. When Params is empty, it covers every active
// credential for the provider.
func Statement(ctx context.Context, providerName string, req module.PaymentReconcile) ([]module.PaymentReconcileItem, error) {
	provider := module.PaymentProviderNamed(providerName)
	if provider == nil || provider.Reconcile == nil {
		return nil, fmt.Errorf("payments: provider %q has no statement", providerName)
	}
	if !Enabled(ctx, providerName) {
		return nil, fmt.Errorf("payments: provider %q is not configured", providerName)
	}
	if len(req.Params) > 0 {
		return provider.Reconcile(ctx, req)
	}
	accounts, err := ActiveCredentialParamsList(ctx, providerName)
	if err != nil {
		return nil, err
	}
	if len(accounts) <= 1 {
		if len(accounts) == 1 {
			req.Params = accounts[0]
		}
		return provider.Reconcile(ctx, req)
	}
	// Credentials of one merchant account (two apps, a rotated key) download
	// the same rows: keep each from the first credential that has it.
	var items []module.PaymentReconcileItem
	from := map[module.PaymentReconcileItem]int{}
	for i, params := range accounts {
		req.Params = params
		rows, err := provider.Reconcile(ctx, req)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if first, ok := from[row]; ok && first != i {
				continue
			}
			from[row] = i
			items = append(items, row)
		}
	}
	return items, nil
}

// Statement providers that expose Reconcile (bill download).
func StatementProviders() []string {
	var names []string
	for _, p := range module.PaymentProviders() {
		if p.Reconcile == nil {
			continue
		}
		if p.Enabled != nil && !p.Enabled() {
			continue
		}
		names = append(names, p.Name)
	}
	return names
}

const (
	MatchOK               = "matched"
	MatchAmountMismatch   = "amount_mismatch"
	MatchStatusMismatch   = "status_mismatch"
	MatchUnmatchedChannel = "unmatched_statement"
	MatchUnmatchedLocal   = "unmatched_local"
)

// StatementMatch is one row of a statement compared to the local ledger.
type StatementMatch struct {
	Match       string `json:"match"`
	Kind        string `json:"kind"`
	ProviderRef string `json:"provider_ref"`
	MerchantSn  string `json:"merchant_sn"`
	Status      string `json:"status"`
	Amount      int64  `json:"amount"`
	Fee         int64  `json:"fee"`
	Currency    string `json:"currency"`
	LocalID     *int64 `json:"local_id"`
	LocalAmount *int64 `json:"local_amount"`
	LocalStatus string `json:"local_status"`
}

// StatementMatchResult is the channel bill plus how it lines up with payments.
type StatementMatchResult struct {
	Provider string           `json:"provider"`
	Items    []StatementMatch `json:"items"`
	Counts   map[string]int   `json:"counts"`
}

// MatchStatement downloads the channel's statement and pairs each line with a
// local payment or refund by merchant order / refund number.
func MatchStatement(ctx context.Context, providerName string, req module.PaymentReconcile) (StatementMatchResult, error) {
	out := StatementMatchResult{Provider: providerName, Counts: map[string]int{}}
	items, err := Statement(ctx, providerName, req)
	if err != nil {
		return out, err
	}
	refs := make([]string, 0, len(items)*2)
	for _, item := range items {
		if item.ProviderRef != "" {
			refs = append(refs, item.ProviderRef)
		}
		if item.MerchantSn != "" && item.MerchantSn != item.ProviderRef {
			refs = append(refs, item.MerchantSn)
		}
	}
	paymentsByRef := map[string]Payment{}
	refundsByRef := map[string]Refund{}
	seenLocal := map[int64]bool{}
	if len(refs) > 0 {
		rows, err := model.Query[Payment]().Where("provider", "=", providerName).WhereIn("provider_ref", refs).Get(ctx)
		if err != nil {
			return out, err
		}
		for _, p := range rows {
			if p.ProviderRef != nil {
				paymentsByRef[*p.ProviderRef] = p
			}
		}
		refunds, err := model.Query[Refund]().WhereIn("provider_ref", refs).Get(ctx)
		if err != nil {
			return out, err
		}
		for _, r := range refunds {
			if r.ProviderRef == nil {
				continue
			}
			p, err := model.Query[Payment]().Find(ctx, r.PaymentID)
			if err != nil || p.Provider != providerName {
				continue
			}
			refundsByRef[*r.ProviderRef] = r
		}
	}

	out.Items = make([]StatementMatch, 0, len(items))
	for _, item := range items {
		m := StatementMatch{
			Kind: item.Kind, ProviderRef: item.ProviderRef, MerchantSn: item.MerchantSn,
			Status: item.Status, Amount: item.Amount, Fee: item.Fee, Currency: item.Currency,
		}
		switch item.Kind {
		case "refund":
			r, ok := refundsByRef[item.ProviderRef]
			if !ok {
				m.Match = MatchUnmatchedChannel
				break
			}
			id, amount := r.ID, r.Amount
			m.LocalID, m.LocalAmount, m.LocalStatus = &id, &amount, r.Status
			m.Match = compareRefund(item, r)
		default:
			p, ok := findPayment(paymentsByRef, item)
			if !ok {
				m.Match = MatchUnmatchedChannel
				break
			}
			id, amount := p.ID, p.Amount
			m.LocalID, m.LocalAmount, m.LocalStatus = &id, &amount, p.Status
			seenLocal[p.ID] = true
			m.Match = compareCollect(item, p)
		}
		out.Counts[m.Match]++
		out.Items = append(out.Items, m)
	}

	if !req.From.IsZero() {
		locals, err := unmatchedLocalPayments(ctx, providerName, req, seenLocal, paymentsByRef)
		if err != nil {
			return out, err
		}
		if len(locals) > 0 {
			locals = dropOnPreviousDay(ctx, providerName, req, locals)
		}
		for _, m := range locals {
			out.Counts[m.Match]++
			out.Items = append(out.Items, m)
		}
	}
	return out, nil
}

// dropOnPreviousDay leaves out payments that are on the statement of the day
// before: paid just before midnight, with the callback after it. If that
// statement can't be had they stay listed.
func dropOnPreviousDay(ctx context.Context, provider string, req module.PaymentReconcile, locals []StatementMatch) []StatementMatch {
	req.From = req.From.AddDate(0, 0, -1)
	req.To = req.From
	items, err := Statement(ctx, provider, req)
	if err != nil {
		return locals
	}
	listed := map[string]bool{}
	for _, item := range items {
		if item.Kind != "refund" {
			listed[item.ProviderRef], listed[item.MerchantSn] = true, true
		}
	}
	return slices.DeleteFunc(locals, func(m StatementMatch) bool {
		return m.ProviderRef != "" && listed[m.ProviderRef]
	})
}

func findPayment(byRef map[string]Payment, item module.PaymentReconcileItem) (Payment, bool) {
	if p, ok := byRef[item.ProviderRef]; ok {
		return p, true
	}
	if item.MerchantSn != "" {
		if p, ok := byRef[item.MerchantSn]; ok {
			return p, true
		}
	}
	return Payment{}, false
}

func compareCollect(item module.PaymentReconcileItem, p Payment) string {
	if item.Amount > 0 && item.Amount != p.Amount {
		return MatchAmountMismatch
	}
	if !collectStatusesAgree(item.Status, p.Status) {
		return MatchStatusMismatch
	}
	return MatchOK
}

func compareRefund(item module.PaymentReconcileItem, r Refund) string {
	if item.Amount > 0 && item.Amount != r.Amount {
		return MatchAmountMismatch
	}
	if !refundStatusesAgree(item.Status, r.Status) {
		return MatchStatusMismatch
	}
	return MatchOK
}

func collectStatusesAgree(statement, local string) bool {
	switch statement {
	case StatusPaid:
		return local == StatusPaid || local == StatusRefunded
	case StatusFailed:
		return local == StatusFailed
	case StatusPending:
		return local == StatusPending
	default:
		return statement == local
	}
}

func refundStatusesAgree(statement, local string) bool {
	switch statement {
	case StatusRefunded:
		return local == RefundSucceeded
	case StatusPending:
		return local == RefundPending
	case StatusFailed:
		return local == RefundFailed
	default:
		return statement == local
	}
}

func unmatchedLocalPayments(ctx context.Context, provider string, req module.PaymentReconcile, seen map[int64]bool, already map[string]Payment) ([]StatementMatch, error) {
	to := req.To
	if to.IsZero() {
		to = req.From
	}
	// PaidAt falls inside the bill window for settled collects.
	rows, err := model.Query[Payment]().
		Where("provider", "=", provider).
		WhereIn("status", []string{StatusPaid, StatusRefunded}).
		Where("paid_at", ">=", req.From.UTC()).
		Where("paid_at", "<", to.Add(24*time.Hour).UTC()).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	var out []StatementMatch
	for _, p := range rows {
		// Collected on the platform's account, whose statement isn't the workspace's.
		if seen[p.ID] || decodeMeta(p.Metadata)["product_source"] == CollectSourcePlatform {
			continue
		}
		if p.ProviderRef != nil {
			if _, ok := already[*p.ProviderRef]; ok {
				continue
			}
		}
		id, amount := p.ID, p.Amount
		ref := ""
		if p.ProviderRef != nil {
			ref = *p.ProviderRef
		}
		out = append(out, StatementMatch{
			Match: MatchUnmatchedLocal, Kind: DirectionCollect, ProviderRef: ref, MerchantSn: ref,
			Status: p.Status, Amount: p.Amount, Currency: p.Currency,
			LocalID: &id, LocalAmount: &amount, LocalStatus: p.Status,
		})
	}
	return out, nil
}
