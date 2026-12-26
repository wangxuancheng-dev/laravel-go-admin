package wechatpay

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/payments"
	wechatpayplugin "plugins/wechatpay"
)

const maxNotifyBody = 1 << 20

func ack() *web.Response {
	return web.JSON(map[string]string{"code": "SUCCESS", "message": "成功"})
}

// notify verifies the signature, then checks the transaction (or refund)
// belongs to the merchant the payment was created with. WeChat's notification
// names no merchant before it is decrypted, so every credential we hold is
// tried; the signing key is WeChat's and shared.
func notify(r *web.Request) (module.PaymentNotifyResult, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxNotifyBody+1))
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	if len(body) > maxNotifyBody {
		return module.PaymentNotifyResult{Response: web.Abort(http.StatusRequestEntityTooLarge)}, nil
	}

	configs, err := candidates(r)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	event, err := decryptWithAny(configs, r.Header, body)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	if event.IsRefund() {
		return notifyRefund(r, event)
	}
	tx, err := event.Transaction()
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}

	payment, found, err := paymentFor(r, tx.OutTradeNo, tx.MchID)
	if err != nil || !found {
		return module.PaymentNotifyResult{Response: ack()}, err
	}

	status := tx.Status()
	var paidAmount int64
	if status == payments.StatusPaid && tx.Amount.Total != payment.Amount {
		return module.PaymentNotifyResult{}, fmt.Errorf("wechatpay: paid %d for a %d payment", tx.Amount.Total, payment.Amount)
	}
	if status == payments.StatusPaid {
		paidAmount = tx.Amount.Total
	}
	result := module.PaymentNotifyResult{Response: ack()}
	// A settled payment ignores a different answer (a closed trade after a paid
	// one). The same one goes through again: the core then posts what it missed.
	if status != payments.StatusPending && (payment.Status == payments.StatusPending || payment.Status == status) {
		result.Updates = []module.PaymentUpdate{{
			PaymentID:   payment.ID,
			Provider:    providerName,
			ProviderRef: tx.OutTradeNo,
			Status:      status,
			PaidAmount:  paidAmount,
			Metadata:    map[string]string{"transaction_id": tx.TransactionID},
		}}
	}
	return result, nil
}

// notifyRefund settles the refund the notice names. The core ignores one it
// already settled, so WeChat's retries are harmless.
func notifyRefund(r *web.Request, event wechatpayplugin.Event) (module.PaymentNotifyResult, error) {
	notice, err := event.Refund()
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	if _, found, err := paymentFor(r, notice.OutTradeNo, notice.MchID); err != nil || !found {
		return module.PaymentNotifyResult{Response: ack()}, err
	}
	status := notice.Status()
	result := module.PaymentNotifyResult{Response: ack()}
	if status == "pending" || notice.OutRefundNo == "" {
		return result, nil
	}
	update := module.PaymentRefundUpdate{
		Provider:    providerName,
		ProviderRef: notice.OutRefundNo,
		Status:      status,
		Amount:      notice.Amount.Refund,
	}
	if status == "failed" {
		update.Error = "wechatpay: refund " + strings.ToLower(notice.State)
	}
	result.Refunds = []module.PaymentRefundUpdate{update}
	return result, nil
}

// paymentFor finds the payment an out_trade_no belongs to and checks the
// notice came from the merchant it was created with. found is false for an
// order that is not ours, which the caller acknowledges so WeChat stops.
func paymentFor(r *web.Request, outTradeNo, mchID string) (payment payments.Payment, found bool, err error) {
	id := wechatpayplugin.PaymentID(outTradeNo)
	if id == 0 {
		return payments.Payment{}, false, nil
	}
	payment, err = model.Find[payments.Payment](r, id)
	if err != nil {
		if db.IsNotFound(err) {
			return payments.Payment{}, false, nil
		}
		return payments.Payment{}, false, err
	}
	if payment.Provider != providerName {
		return payments.Payment{}, false, fmt.Errorf("wechatpay: payment %d belongs to %s", id, payment.Provider)
	}
	params, err := payments.CredentialParamsForPaymentID(r, id, providerName)
	if err != nil {
		return payments.Payment{}, false, err
	}
	if mch := configFromParams(params).MchID; mch == "" || mch != mchID {
		return payments.Payment{}, false, errors.New("wechatpay: notification is for another merchant")
	}
	return payment, true, nil
}

func decryptWithAny(configs []wechatpayplugin.Config, header http.Header, body []byte) (wechatpayplugin.Event, error) {
	err := errors.New("wechatpay: no credentials configured")
	for _, cfg := range configs {
		event, verr := wechatpayplugin.VerifyEvent(cfg, header, body)
		if verr == nil {
			return event, nil
		}
		err = verr
	}
	return wechatpayplugin.Event{}, err
}

// candidates are every active WeChat Pay credential the request's database
// holds, and the platform's when tenancy is on (a tenant may sell through a
// platform product).
func candidates(r *web.Request) ([]wechatpayplugin.Config, error) {
	scopes := []context.Context{r}
	if tenancy.Enabled(r) {
		scopes = append(scopes, tenancy.Platform(r))
	}
	var out []wechatpayplugin.Config
	for _, ctx := range scopes {
		rows, err := model.Query[payments.Credential]().
			Where("provider", "=", providerName).
			Where("status", "=", payments.CredentialActive).
			Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			cfg, err := payments.OpenConfig(ctx, row.Config)
			if err != nil {
				return nil, err
			}
			out = append(out, configFromParams(payments.ProviderParams(providerName, cfg, nil)))
		}
	}
	return out, nil
}
