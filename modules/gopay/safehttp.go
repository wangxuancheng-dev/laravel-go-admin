package gopay

import (
	"app/internal/safeurl"
	"plugins/gopay/apple"
	"plugins/gopay/paypal"
)

func init() {
	apple.RoundTripper = safeurl.Transport()
	paypal.RoundTripper = safeurl.Transport()
}
