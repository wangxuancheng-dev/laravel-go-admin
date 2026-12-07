package wechatpay

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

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

// notify verifies the signature, then checks the transaction belongs to the
// merchant the payment was created with and pays the amount we asked for.
// WeChat's notification names no merchant before it is decrypted, so every
// credential we hold is tried; the signing key is WeChat's and shared.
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
	tx, err := decryptWithAny(configs, r.Header, body)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}

	id := wechatpayplugin.PaymentID(tx.OutTradeNo)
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
		return module.PaymentNotifyResult{}, fmt.Errorf("wechatpay: payment %d belongs to %s", id, payment.Provider)
	}
	params, err := payments.CredentialParamsForPaymentID(r, id, providerName)
	if err != nil {
		return module.PaymentNotifyResult{}, err
	}
	if mch := envConfig(params).MchID; mch == "" || mch != tx.MchID {
		return module.PaymentNotifyResult{}, errors.New("wechatpay: notification is for another merchant")
	}

	status := tx.Status()
	if status == payments.StatusPaid && tx.Amount.Total != payment.Amount {
		return module.PaymentNotifyResult{}, fmt.Errorf("wechatpay: paid %d for a %d payment", tx.Amount.Total, payment.Amount)
	}
	result := module.PaymentNotifyResult{Response: ack()}
	// A settled payment ignores later notices (a closed trade after a paid one).
	if status != payments.StatusPending && payment.Status == payments.StatusPending {
		result.Updates = []module.PaymentUpdate{{
			PaymentID:   id,
			Provider:    providerName,
			ProviderRef: tx.OutTradeNo,
			Status:      status,
			Metadata:    map[string]string{"transaction_id": tx.TransactionID},
		}}
	}
	return result, nil
}

func decryptWithAny(configs []wechatpayplugin.Config, header http.Header, body []byte) (wechatpayplugin.Transaction, error) {
	err := errors.New("wechatpay: no credentials configured")
	for _, cfg := range configs {
		tx, verr := wechatpayplugin.VerifyNotify(cfg, header, body)
		if verr == nil {
			return tx, nil
		}
		err = verr
	}
	return wechatpayplugin.Transaction{}, err
}

// candidates are the env merchant plus every active WeChat Pay credential the
// request's database holds, and the platform's when tenancy is on (a tenant
// may sell through a platform product).
func candidates(r *web.Request) ([]wechatpayplugin.Config, error) {
	scopes := []context.Context{r}
	if tenancy.Enabled(r) {
		scopes = append(scopes, tenancy.Platform(r))
	}
	out := []wechatpayplugin.Config{envConfig(nil)}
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
			out = append(out, envConfig(payments.ProviderParams(providerName, cfg, nil)))
		}
	}
	return out, nil
}
