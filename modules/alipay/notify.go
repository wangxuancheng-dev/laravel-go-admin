package alipay

import (
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/module"
	"app/modules/payments"
	alipayplugin "plugins/alipay"
)

func ack() *web.Response { return web.Text("success") }

// notify finds the payment from out_trade_no to pick the credential it was
// created with, then verifies the signature with that credential's Alipay
// public key and checks the amount paid.
func notify(r *web.Request) (module.PaymentNotifyResult, error) {
	if err := r.ParseForm(); err != nil {
		return module.PaymentNotifyResult{}, err
	}
	form := map[string]string{}
	for k := range r.PostForm {
		form[k] = r.PostForm.Get(k)
	}

	id := alipayplugin.PaymentID(form["out_trade_no"])
	if id == 0 {
		return module.PaymentNotifyResult{Response: ack()}, nil
	}
	payment, err := model.Find[payments.Payment](r, id)
	if err != nil {
		if db.IsNotFound(err) {
			return module.PaymentNotifyResult{Response: ack()}, nil
		}
		return module.PaymentNotifyResult{}, err
	}
	if payment.Provider != providerName {
		return module.PaymentNotifyResult{}, fmt.Errorf("alipay: payment %d belongs to %s", id, payment.Provider)
	}
	params, err := payments.CredentialParamsForPaymentID(r, id, providerName)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	tx, err := alipayplugin.VerifyNotify(configFromParams(params), form)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}

	if tx.IsRefund() {
		return notifyRefund(tx), nil
	}
	status := tx.Status()
	var paidAmount int64
	if status == payments.StatusPaid {
		fen, err := tx.AmountFen()
		if err != nil {
			return module.PaymentNotifyResult{}, err
		}
		if fen != payment.Amount {
			return module.PaymentNotifyResult{}, fmt.Errorf("alipay: paid %d for a %d payment", fen, payment.Amount)
		}
		paidAmount = fen
	}
	result := module.PaymentNotifyResult{Response: ack()}
	// A settled payment ignores a different answer (a closed trade after a paid
	// one). The same one goes through again: the core then posts what it missed.
	if status != payments.StatusPending && (payment.Status == payments.StatusPending || payment.Status == status) {
		result.Updates = []module.PaymentUpdate{{
			PaymentID:   id,
			Provider:    providerName,
			ProviderRef: tx.OutTradeNo,
			Status:      status,
			PaidAmount:  paidAmount,
			Metadata:    map[string]string{"trade_no": tx.TradeNo},
		}}
	}
	return result, nil
}

// notifyRefund settles the refund a trade notification reports through
// out_biz_no, the request number our refund was made with. Alipay sends it
// only once the money has moved, and the core ignores a repeat. Its trade
// status (a fully refunded trade reads TRADE_CLOSED) says nothing new about
// the payment, so no payment update is made.
func notifyRefund(tx alipayplugin.Transaction) module.PaymentNotifyResult {
	result := module.PaymentNotifyResult{Response: ack()}
	if tx.OutBizNo == "" {
		return result
	}
	result.Refunds = []module.PaymentRefundUpdate{{
		Provider:    providerName,
		ProviderRef: tx.OutBizNo,
		Status:      "refunded",
	}}
	return result
}
