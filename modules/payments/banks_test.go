package payments

import "testing"

func TestBankByCode(t *testing.T) {
	b, ok := BankByCode("VN_VCB")
	if !ok || b.Name != "Vietcombank" || b.Currency != "VND" {
		t.Fatalf("got %#v ok=%v", b, ok)
	}
	if _, ok := BankByCode("NOPE"); ok {
		t.Fatal("expected missing")
	}
}

func TestBanksForCurrency(t *testing.T) {
	vn := BanksForCurrency("vnd")
	if len(vn) == 0 {
		t.Fatal("expected VND banks")
	}
	cny := BanksForCurrency("CNY")
	if len(cny) != 0 {
		t.Fatalf("CNY should have no banks, got %d", len(cny))
	}
}

func TestProductNeedsBank(t *testing.T) {
	if ProductNeedsBank(Product{Direction: DirectionPayout, RequiresBank: true}) != true {
		t.Fatal("expected required")
	}
	if ProductNeedsBank(Product{Direction: DirectionPayout, RequiresBank: false, Currency: "VND"}) {
		t.Fatal("explicit false must win")
	}
	if ProductNeedsBank(Product{Direction: DirectionCollect, RequiresBank: true}) {
		t.Fatal("collect never needs bank")
	}
}

func TestPayoutBankParams(t *testing.T) {
	required := Product{Direction: DirectionPayout, RequiresBank: true}
	if _, err := payoutBankParams(required, ""); err == nil {
		t.Fatal("expected required error")
	}
	if _, err := payoutBankParams(required, "NOPE"); err == nil {
		t.Fatal("expected unknown bank")
	}
	got, err := payoutBankParams(required, "VN_VCB")
	if err != nil || got["unified_bank_code"] != "VN_VCB" {
		t.Fatalf("got %#v err=%v", got, err)
	}

	optional := Product{Direction: DirectionPayout, RequiresBank: false}
	got, err = payoutBankParams(optional, "")
	if err != nil || got != nil {
		t.Fatalf("blank optional: %#v err=%v", got, err)
	}
	got, err = payoutBankParams(optional, "VN_VCB")
	if err != nil || got["unified_bank_code"] != "VN_VCB" {
		t.Fatalf("catalogue optional: %#v err=%v", got, err)
	}
	got, err = payoutBankParams(optional, "ICBC")
	if err != nil || got["bank_code"] != "ICBC" || got["unified_bank_code"] != "" {
		t.Fatalf("freeform optional: %#v err=%v", got, err)
	}
}

func TestScaleAmount(t *testing.T) {
	if got := ScaleAmount(10, 10000); got != 100000 {
		t.Fatalf("got %d", got)
	}
	if got := ScaleAmount(10, 1); got != 10 {
		t.Fatalf("got %d", got)
	}
}

func TestProviderParamsCopiesWhenUnmapped(t *testing.T) {
	// No PaymentProvider registered in this package's unit tests → copy as-is.
	out := ProviderParams("custom", CredentialConfig{
		"merchant_sn": "M1", "gateway": "https://gw.test",
	}, map[string]string{"pay_method": "QR"})
	if out["merchant_sn"] != "M1" || out["gateway"] != "https://gw.test" || out["pay_method"] != "QR" {
		t.Fatalf("got %#v", out)
	}
}
