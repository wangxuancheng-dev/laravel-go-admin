package payments

import "strings"

// CurrencyKind distinguishes ledger / form behaviour for a currency code.
type CurrencyKind string

const (
	CurrencyFiat   CurrencyKind = "fiat"
	CurrencyCrypto CurrencyKind = "crypto"
)

// Currency is one entry in the platform's common currency list for admin
// selects. Not a DB table—add codes here when a channel needs them.
type Currency struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// Scale is the default channel units per whole currency unit (wallet
	// deposits, plan pricing display helpers). 1 means whole units only.
	Scale int64 `json:"scale"`
	// Kind drives wallet fields (tx hash / address vs bank ref) and display
	// decimals. Empty means fiat.
	Kind CurrencyKind `json:"kind,omitempty"`
}

// Currencies lists common codes used on credential, product, plan, and wallet forms.
func Currencies() []Currency {
	out := make([]Currency, len(commonCurrencies))
	copy(out, commonCurrencies)
	return out
}

// KnownCurrency reports whether code is in the common list (case-insensitive).
func KnownCurrency(code string) bool {
	return lookup(code) != nil
}

// DefaultScale returns the listed scale for code, or 0 when unknown.
func DefaultScale(code string) int64 {
	if c := lookup(code); c != nil {
		return c.Scale
	}
	return 0
}

// IsCryptoCurrency reports whether code is listed as crypto (or matches a
// known crypto code). Unknown codes are treated as fiat.
func IsCryptoCurrency(code string) bool {
	if c := lookup(code); c != nil {
		return c.Kind == CurrencyCrypto
	}
	return false
}

func lookup(code string) *Currency {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return nil
	}
	for i := range commonCurrencies {
		if commonCurrencies[i].Code == code {
			return &commonCurrencies[i]
		}
	}
	return nil
}

func fiat(code, name string, scale int64) Currency {
	return Currency{Code: code, Name: name, Scale: scale, Kind: CurrencyFiat}
}

func crypto(code, name string, scale int64) Currency {
	return Currency{Code: code, Name: name, Scale: scale, Kind: CurrencyCrypto}
}

var commonCurrencies = []Currency{
	fiat("CNY", "Chinese Yuan", 100),
	fiat("USD", "US Dollar", 100),
	crypto("USDT-TRC20", "USDT (TRC20)", 1_000_000),
	crypto("USDT-ERC20", "USDT (ERC20)", 1_000_000),
	fiat("EUR", "Euro", 100),
	fiat("GBP", "British Pound", 100),
	fiat("JPY", "Japanese Yen", 1),
	fiat("HKD", "Hong Kong Dollar", 100),
	fiat("TWD", "New Taiwan Dollar", 100),
	fiat("SGD", "Singapore Dollar", 100),
	fiat("AUD", "Australian Dollar", 100),
	fiat("CAD", "Canadian Dollar", 100),
	fiat("CHF", "Swiss Franc", 100),
	fiat("KRW", "South Korean Won", 1),
	fiat("THB", "Thai Baht", 100),
	fiat("VND", "Vietnamese Dong", 1),
	fiat("IDR", "Indonesian Rupiah", 1),
	fiat("MYR", "Malaysian Ringgit", 100),
	fiat("PHP", "Philippine Peso", 100),
	fiat("INR", "Indian Rupee", 100),
	fiat("BRL", "Brazilian Real", 100),
	fiat("MXN", "Mexican Peso", 100),
	fiat("AED", "UAE Dirham", 100),
	fiat("SAR", "Saudi Riyal", 100),
	fiat("TRY", "Turkish Lira", 100),
	fiat("RUB", "Russian Ruble", 100),
	fiat("NGN", "Nigerian Naira", 100),
}
