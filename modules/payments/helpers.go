package payments

import (
	"strconv"
	"strings"

	"go.laravel.com/web"

	"app/internal/tenancy"
)

func tenancyPath(r *web.Request, path string) string {
	return tenancy.Path(r, path)
}

// MetaValue reads one key of a payment's or payout's metadata JSON.
func MetaValue(metadata, key string) string {
	return decodeMeta(metadata)[key]
}

func formatInt64(id int64) string {
	return strconv.FormatInt(id, 10)
}

func normalizeCurrency(currency string) string {
	return strings.ToLower(strings.TrimSpace(currency))
}

// Meta is the payment's metadata as a map (never nil).
func (p Payment) Meta() map[string]string {
	return decodeMeta(p.Metadata)
}

// SameCurrency compares currency codes the way payments record them.
func SameCurrency(a, b string) bool {
	return normalizeCurrency(a) == normalizeCurrency(b)
}
