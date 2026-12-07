package payments

import (
	"fmt"
	"strings"
)

// Bank is one entry in the platform bank catalogue shown when a payout product
// requires bank selection. Only VN channels that need a bank code use this list;
// other currencies leave RequiresBank off and pass a free-form bank_code or none.
// Ocean maps Code → channel bankCode (VN_VCB → VCB); new packages need not.
type Bank struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Currency string `json:"currency"` // ISO 4217
}

// Banks lists platform bank codes for payout forms that require a bank.
func Banks() []Bank {
	out := make([]Bank, len(vnBanks))
	copy(out, vnBanks)
	return out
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

// BankByCode returns a catalogue bank, or false.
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
	return p.RequiresBank
}

// payoutBankParams maps a submitted bank value for a payout product.
// Required products must pick a catalogue code; optional products may send a
// catalogue code, a free-form channel bank_code, or nothing.
func payoutBankParams(product Product, submitted string) (map[string]string, error) {
	code := strings.TrimSpace(submitted)
	if ProductNeedsBank(product) {
		if code == "" {
			return nil, fmt.Errorf("payments: bank code required")
		}
		if _, ok := BankByCode(code); !ok {
			return nil, fmt.Errorf("payments: unknown bank %q", code)
		}
		return map[string]string{"unified_bank_code": code}, nil
	}
	if code == "" {
		return nil, nil
	}
	if _, ok := BankByCode(code); ok {
		return map[string]string{"unified_bank_code": code}, nil
	}
	return map[string]string{"bank_code": code}, nil
}

// Platform-owned VN catalogue. Channels that need bank mapping (Ocean) keep
// their own MapBankCode; packages for other currencies do not use this list.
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
