package ocean

// MapBankCode maps a platform catalogue code (VN_*) to Ocean/JustPay bankCode.
// CN_* catalogue codes are not mapped here—Ocean's VN API has no CN bank list.
func MapBankCode(unified string) (string, bool) {
	code, ok := bankMap[unified]
	return code, ok
}

var bankMap = map[string]string{
	"VN_VCB":  "VCB",
	"VN_ICB":  "ICB",
	"VN_BIDV": "BIDV",
	"VN_VBA":  "VBA",
	"VN_TCB":  "TCB",
	"VN_MB":   "MB",
	"VN_ACB":  "ACB",
	"VN_VPB":  "VPB",
	"VN_TPB":  "TPB",
	"VN_STB":  "STB",
	"VN_HDB":  "HDB",
	"VN_VIB":  "VIB",
	"VN_SHB":  "SHB",
	"VN_EIB":  "EIB",
	"VN_MSB":  "MSB",
	"VN_OCB":  "OCB",
	"VN_MOMO": "MOMO",
}
