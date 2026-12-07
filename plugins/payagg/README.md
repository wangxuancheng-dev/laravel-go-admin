# payagg — portable payment driver kit

Stdlib-only Go package for JustPay-style (and similar) payment channels. Host apps store orders and credentials; this kit handles signing, HTTP to the channel, and parsing callbacks.

## Install

In this monorepo:

```go
require plugins/payagg v0.0.0

replace plugins/payagg => ./plugins/payagg
```

From another repo, copy `plugins/payagg` or point `replace` at a checkout of this tree. Blank-import each channel so it registers:

```go
import (
    "plugins/payagg"
    _ "plugins/payagg/justpay" // same protocol as ocean, JUSTPAY_* env
    _ "plugins/payagg/ocean"
)
```

## What the host must do

1. Persist a pending payment / payout row (your DB).
2. Resolve merchant `Config` (env install default and/or encrypted credential).
3. Call `Driver.Collect` / `Driver.Payout`.
4. Expose callback URLs; on notify, load `Config` for that order, call `ParseCollectNotify` / `ParsePayoutNotify`, then mark the row paid/failed.
5. Map `Driver.MapCredential` when storing admin credentials as checkout params.

## Minimal collect + notify

```go
d := payagg.Named("ocean")
cfg := ocean.FromEnv() // or overlay DB credential via d.ApplyParams

result, err := d.Collect(ctx, cfg, payagg.CollectRequest{
    ID: orderID, Amount: amountLi, Currency: "VND",
    Params: map[string]string{
        "callback_url": "https://app.example/payments/ocean/notify",
        "return_url":   "https://app.example/pay/done",
        "pay_method":   "QR",
        "user_id":      userID,
    },
})
// save result.ProviderRef on the order; send result.URL / result.QRCode to the client

func notify(w http.ResponseWriter, r *http.Request) {
    cfg := configForOrder(r) // from merchantTradeSn P{id} → your DB → secret
    parsed, err := d.ParseCollectNotify(r, cfg)
    if err != nil {
        http.Error(w, err.Error(), 400)
        return
    }
    for _, u := range parsed.Updates {
        applyPaidOrFailed(u) // your ledger
    }
    w.Write([]byte(parsed.ResponseBody))
}
```

## Refund and reconciliation

Both are optional. A driver that has a documented endpoint implements `Refund` (`RefundRequest` → `RefundResult`) and `Reconcile` (`ReconcileRequest` → `[]ReconcileItem`, the channel's statement for a time range) and lists `"refund"` / `"reconcile"` in `Capabilities`. Every other driver embeds `payagg.Unsupported`, which answers `ErrUnsupported`; `payagg.Supports(d, "refund")` tells a host whether to call. Ocean's integration docs list neither, so it embeds `Unsupported` and the host records a manual refund and reconciles by querying pending orders.

## HTTP client

Ocean uses `ocean.HTTPClient` (`net/http`). Tests or hosts that already fake outbound HTTP can point it at their transport:

```go
ocean.SetHTTPClient(&http.Client{Transport: fake.Transport(http.DefaultTransport)})
```

## Adding a channel

1. Create `plugins/payagg/<name>/` with client + `Driver` implementing `payagg.Driver`.
2. `func init() { payagg.Register(Driver{}) }`.
3. Host blank-imports the package. No changes to the kit core.

Stripe and other non–JustPay protocols stay outside this package.

## This app

[`modules/payagg`](../../modules/payagg) adapts every registered driver to `module.PaymentProvider` (Inertia admin, tenancy, product credentials). See also [`docs/plugins.md`](../../docs/plugins.md).
