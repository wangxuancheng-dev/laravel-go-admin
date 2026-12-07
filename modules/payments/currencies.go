package payments

import "strings"

// Currency is one entry in the platform's common currency list for admin
// selects. Not a DB table—add codes here when a channel needs them.
type Currency struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// Currencies lists common codes used on credential and product forms.
func Currencies() []Currency {
	out := make([]Currency, len(commonCurrencies))
	copy(out, commonCurrencies)
	return out
}

// KnownCurrency reports whether code is in the common list (case-insensitive).
func KnownCurrency(code string) bool {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return false
	}
	for _, c := range commonCurrencies {
		if c.Code == code {
			return true
		}
	}
	return false
}

var commonCurrencies = []Currency{
	{Code: "CNY", Name: "Chinese Yuan"},
	{Code: "USD", Name: "US Dollar"},
	{Code: "USDT-TRC20", Name: "USDT (TRC20)"},
	{Code: "USDT-ERC20", Name: "USDT (ERC20)"},
	{Code: "EUR", Name: "Euro"},
	{Code: "GBP", Name: "British Pound"},
	{Code: "JPY", Name: "Japanese Yen"},
	{Code: "HKD", Name: "Hong Kong Dollar"},
	{Code: "TWD", Name: "New Taiwan Dollar"},
	{Code: "SGD", Name: "Singapore Dollar"},
	{Code: "AUD", Name: "Australian Dollar"},
	{Code: "CAD", Name: "Canadian Dollar"},
	{Code: "CHF", Name: "Swiss Franc"},
	{Code: "KRW", Name: "South Korean Won"},
	{Code: "THB", Name: "Thai Baht"},
	{Code: "VND", Name: "Vietnamese Dong"},
	{Code: "IDR", Name: "Indonesian Rupiah"},
	{Code: "MYR", Name: "Malaysian Ringgit"},
	{Code: "PHP", Name: "Philippine Peso"},
	{Code: "INR", Name: "Indian Rupee"},
	{Code: "BRL", Name: "Brazilian Real"},
	{Code: "MXN", Name: "Mexican Peso"},
	{Code: "AED", Name: "UAE Dirham"},
	{Code: "SAR", Name: "Saudi Riyal"},
	{Code: "TRY", Name: "Turkish Lira"},
	{Code: "RUB", Name: "Russian Ruble"},
	{Code: "NGN", Name: "Nigerian Naira"},
}
