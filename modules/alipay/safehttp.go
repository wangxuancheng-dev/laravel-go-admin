package alipay

import (
	"app/internal/safeurl"
	alipayplugin "plugins/alipay"
)

func init() {
	alipayplugin.RoundTripper = safeurl.Transport()
}
