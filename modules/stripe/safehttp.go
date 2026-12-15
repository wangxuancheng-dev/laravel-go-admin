package stripe

import (
	"app/internal/safeurl"
	stripeplugin "plugins/stripe"
)

func init() {
	stripeplugin.RoundTripper = safeurl.Transport()
}
