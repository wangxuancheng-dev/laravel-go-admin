package payments

import "strings"

// reservedMetadataKeys are owned by the payment core and must not be set by
// public clients (they would be overwritten or confuse settlement). The wallet
// debits "fee", which only the channel's callback may report.
var reservedMetadataKeys = map[string]struct{}{
	"fee":            {},
	"order_id":       {},
	"order_number":   {},
	"product_id":     {},
	"product_source": {},
}

// ClientMetadata copies client-supplied metadata for persistence and echo.
// Empty keys and reserved payment keys are dropped; the result is never nil.
func ClientMetadata(in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if _, reserved := reservedMetadataKeys[k]; reserved {
			continue
		}
		out[k] = v
	}
	return out
}

// MergeMetadata writes extras into dst without replacing existing keys.
func MergeMetadata(dst map[string]string, extras map[string]string) map[string]string {
	if dst == nil {
		dst = map[string]string{}
	}
	for k, v := range extras {
		if _, ok := dst[k]; ok {
			continue
		}
		dst[k] = v
	}
	return dst
}
