package payments

import (
	"fmt"
	"strings"
)

// Bank is one entry in the platform bank catalogue shown on collect/payout
// when the product's currency has listed banks (or RequiresBank is on).
// Channels that need a channel-specific code map unified Code → bankCode
// (Ocean: VN_VCB → VCB). Free-form bank_code remains when there is no catalogue
// match and RequiresBank is off.
type Bank struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Currency string `json:"currency"` // ISO 4217
}

// Banks lists platform bank codes for forms that require a bank.
func Banks() []Bank {
	out := make([]Bank, 0, len(vnBanks)+len(cnBanks))
	out = append(out, vnBanks...)
	out = append(out, cnBanks...)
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

// ProductNeedsBank reports whether a product must collect a bank code.
func ProductNeedsBank(p Product) bool {
	return p.RequiresBank
}

// BankParams maps a submitted bank value for collect or payout.
func BankParams(product Product, submitted string) (map[string]string, error) {
	return resolveBankParams(product, submitted)
}

// resolveBankParams maps a submitted bank value for collect or payout.
// Required products must pick a catalogue code; optional products may send a
// catalogue code, a free-form channel bank_code, or nothing.
func resolveBankParams(product Product, submitted string) (map[string]string, error) {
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

// Platform-owned catalogues. Channels that need a channel-specific bank code
// keep their own MapBankCode (Ocean/JustPay map VN_*; a CN payout driver maps
// CN_* when its API documents codes). Unified codes stay stable for /pay.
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

var cnBanks = []Bank{
	{Code: "CN_ICBC", Name: "工商银行", Currency: "CNY"},
	{Code: "CN_CCB", Name: "建设银行", Currency: "CNY"},
	{Code: "CN_ABC", Name: "农业银行", Currency: "CNY"},
	{Code: "CN_BOC", Name: "中国银行", Currency: "CNY"},
	{Code: "CN_COMM", Name: "交通银行", Currency: "CNY"},
	{Code: "CN_PSBC", Name: "邮储银行", Currency: "CNY"},
	{Code: "CN_CMB", Name: "招商银行", Currency: "CNY"},
	{Code: "CN_SPDB", Name: "浦发银行", Currency: "CNY"},
	{Code: "CN_CIB", Name: "兴业银行", Currency: "CNY"},
	{Code: "CN_CMBC", Name: "民生银行", Currency: "CNY"},
	{Code: "CN_CEB", Name: "光大银行", Currency: "CNY"},
	{Code: "CN_CITIC", Name: "中信银行", Currency: "CNY"},
	{Code: "CN_PAB", Name: "平安银行", Currency: "CNY"},
	{Code: "CN_HXB", Name: "华夏银行", Currency: "CNY"},
	{Code: "CN_GDB", Name: "广发银行", Currency: "CNY"},
	{Code: "CN_BOB", Name: "北京银行", Currency: "CNY"},
	{Code: "CN_BOS", Name: "上海银行", Currency: "CNY"},
	{Code: "CN_NJCB", Name: "南京银行", Currency: "CNY"},
	{Code: "CN_NBCB", Name: "宁波银行", Currency: "CNY"},
}
