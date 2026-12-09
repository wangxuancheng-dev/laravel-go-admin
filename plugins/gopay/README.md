# gopay — SDK kit plugin

Wraps [github.com/go-pay/gopay](https://github.com/go-pay/gopay). This is a
**kit**: one install (`plugins/gopay` + `modules/gopay`) exposes several
payment channels as separate `PaymentProvider` names.

## Enabled channels

| Provider name | Subpackage | Role |
| --- | --- | --- |
| `paypal` | [`paypal/`](paypal) | Collect (Orders v2), webhook notify, query, refund |
| `apple` | [`apple/`](apple) | IAP receipt verify / settle |

gopay’s WeChat / Alipay clients are **not** wired here — those stay as the
first-party plugins `wechatpay` and `alipay`.

## Install

```text
require plugins/gopay v0.0.0
replace plugins/gopay => ./plugins/gopay
```

Add `gopay.Module` in `bootstrap/app.go`. Configure each channel under
**Payments → Credentials** only (no env fallback).

## Add another gopay channel

1. New subpackage `plugins/gopay/<channel>/` with our types only (modules must
   not import `github.com/go-pay/gopay`).
2. Register one more `PaymentProvider` in `modules/gopay` with a **globally
   unique** `Name` (no two kits may claim the same name in one install).
3. No edits to `modules/payments` or `internal/module` hooks.

## Future kits

Another third-party SDK gets its own `plugins/<kit>` + `modules/<kit>`, same
shape — not nested under gopay.
