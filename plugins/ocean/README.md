# ocean — Ocean / 海洋支付 client

Stdlib-only Go package for Ocean collect, payout, query, balance, and signed
callbacks. Host apps store orders and credentials; this package handles signing,
HTTP to the channel, and parsing notifications.

## This app

[`modules/ocean`](../../modules/ocean) registers a `PaymentProvider`. Configure
the merchant in admin **Payments → Credentials** and bind it to a product.
