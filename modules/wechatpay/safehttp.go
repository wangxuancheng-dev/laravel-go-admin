package wechatpay

import (
	"app/internal/safeurl"
	wechatpayplugin "plugins/wechatpay"
)

func init() {
	wechatpayplugin.RoundTripper = safeurl.Transport()
}
