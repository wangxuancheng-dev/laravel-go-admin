package payments

import "strings"

// Bank is one entry in the app's unified bank catalogue. Drivers map Code to
// their own channel codes (see plugins/payagg/ocean.MapBankCode).
type Bank struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Currency string `json:"currency"` // ISO 4217; empty = multi
}

// Banks lists unified codes used on payout forms. Add entries here; each
// driver keeps its own map. Currencies with no banks (e.g. CNY) simply omit rows.
func Banks() []Bank {
	return append(append([]Bank{}, vnBanks...), brBanks...)
}

// BanksForCurrency returns banks for an ISO currency (case-insensitive).
// Empty currency returns the full catalogue.
func BanksForCurrency(currency string) []Bank {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" {
		return Banks()
	}
	var out []Bank
	for _, b := range Banks() {
		if b.Currency == "" || strings.EqualFold(b.Currency, currency) {
			out = append(out, b)
		}
	}
	return out
}

// BankByCode returns a unified bank, or false.
func BankByCode(code string) (Bank, bool) {
	for _, b := range Banks() {
		if b.Code == code {
			return b, true
		}
	}
	return Bank{}, false
}

// ProductNeedsBank reports whether a payout product must collect a bank code.
func ProductNeedsBank(p Product) bool {
	if p.Direction == DirectionCollect {
		return false
	}
	if p.RequiresBank {
		return true
	}
	// Explicit false stays false even when the currency has a catalogue.
	return false
}

var vnBanks = []Bank{
	{Code: "VN_VCB", Name: "Vietcombank", Currency: "VND"},
	{Code: "VN_ICB", Name: "VietinBank", Currency: "VND"},
	{Code: "VN_BIDV", Name: "BIDV", Currency: "VND"},
	{Code: "VN_VBA", Name: "Agribank", Currency: "VND"},
	{Code: "VN_TCB", Name: "Techcombank", Currency: "VND"},
	{Code: "VN_MB", Name: "MBBank", Currency: "VND"},
	{Code: "VN_ACB", Name: "ACB", Currency: "VND"},
	{Code: "VN_VPB", Name: "VPBank", Currency: "VND"},
	{Code: "VN_TPB", Name: "TPBank", Currency: "VND"},
	{Code: "VN_STB", Name: "Sacombank", Currency: "VND"},
	{Code: "VN_HDB", Name: "HDBank", Currency: "VND"},
	{Code: "VN_VIB", Name: "VIB", Currency: "VND"},
	{Code: "VN_SHB", Name: "SHB", Currency: "VND"},
	{Code: "VN_EIB", Name: "Eximbank", Currency: "VND"},
	{Code: "VN_MSB", Name: "MSB", Currency: "VND"},
	{Code: "VN_OCB", Name: "OCB", Currency: "VND"},
	{Code: "VN_MOMO", Name: "MoMo", Currency: "VND"},
}

var brBanks = []Bank{
	// PIX payouts use account_type, not bank code; keep empty list for BR banks.
}
