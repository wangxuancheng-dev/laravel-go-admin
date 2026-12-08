package payments

import "strings"

// Currency is one entry in the platform's common currency list for admin
// selects. Not a DB table—add codes here when a channel needs them.
type Currency struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// Scale is the default channel units per whole currency unit (wallet
	// deposits, plan pricing display helpers). 1 means whole units only.
	Scale int64 `json:"scale"`
}

// Currencies lists common codes used on credential, product, plan, and wallet forms.
func Currencies() []Currency {
	out := make([]Currency, len(commonCurrencies))
	copy(out, commonCurrencies)
	return out
}

// KnownCurrency reports whether code is in the common list (case-insensitive).
func KnownCurrency(code string) bool {
	return DefaultScale(code) > 0
}

// DefaultScale returns the listed scale for code, or 0 when unknown.
func DefaultScale(code string) int64 {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return 0
	}
	for _, c := range commonCurrencies {
		if c.Code == code {
			return c.Scale
		}
	}
	return 0
}

var commonCurrencies = []Currency{
	{Code: "CNY", Name: "Chinese Yuan", Scale: 100},
	{Code: "USD", Name: "US Dollar", Scale: 100},
	{Code: "USDT-TRC20", Name: "USDT (TRC20)", Scale: 1_000_000},
	{Code: "USDT-ERC20", Name: "USDT (ERC20)", Scale: 1_000_000},
	{Code: "EUR", Name: "Euro", Scale: 100},
	{Code: "GBP", Name: "British Pound", Scale: 100},
	{Code: "JPY", Name: "Japanese Yen", Scale: 1},
	{Code: "HKD", Name: "Hong Kong Dollar", Scale: 100},
	{Code: "TWD", Name: "New Taiwan Dollar", Scale: 100},
	{Code: "SGD", Name: "Singapore Dollar", Scale: 100},
	{Code: "AUD", Name: "Australian Dollar", Scale: 100},
	{Code: "CAD", Name: "Canadian Dollar", Scale: 100},
	{Code: "CHF", Name: "Swiss Franc", Scale: 100},
	{Code: "KRW", Name: "South Korean Won", Scale: 1},
	{Code: "THB", Name: "Thai Baht", Scale: 100},
	{Code: "VND", Name: "Vietnamese Dong", Scale: 1},
	{Code: "IDR", Name: "Indonesian Rupiah", Scale: 1},
	{Code: "MYR", Name: "Malaysian Ringgit", Scale: 100},
	{Code: "PHP", Name: "Philippine Peso", Scale: 100},
	{Code: "INR", Name: "Indian Rupee", Scale: 100},
	{Code: "BRL", Name: "Brazilian Real", Scale: 100},
	{Code: "MXN", Name: "Mexican Peso", Scale: 100},
	{Code: "AED", Name: "UAE Dirham", Scale: 100},
	{Code: "SAR", Name: "Saudi Riyal", Scale: 100},
	{Code: "TRY", Name: "Turkish Lira", Scale: 100},
	{Code: "RUB", Name: "Russian Ruble", Scale: 100},
	{Code: "NGN", Name: "Nigerian Naira", Scale: 100},
}
