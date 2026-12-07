package payagg

import (
	"testing"

	payaggplugin "plugins/payagg"
)

func TestOceanMapCredential(t *testing.T) {
	d := payaggplugin.Named("ocean")
	if d == nil {
		t.Fatal("ocean driver not registered")
	}
	out := d.MapCredential(map[string]string{
		"merchant_sn": "M1",
		"api_secret":  "sec",
		"gateway":     "https://gw.test",
		"extra":       "x",
	})
	if out["ocean_merchant_sn"] != "M1" || out["ocean_api_secret"] != "sec" || out["ocean_gateway"] != "https://gw.test" {
		t.Fatalf("got %#v", out)
	}
	if out["extra"] != "x" {
		t.Fatalf("lost extra %#v", out)
	}
}

func TestJustPayIsRegisteredAsProvider(t *testing.T) {
	if payaggplugin.Named("justpay") == nil {
		t.Fatal("justpay driver not registered")
	}
	var found bool
	for _, p := range Module.PaymentProviders {
		if p.Name == "justpay" {
			found = true
			if p.Refund != nil {
				t.Error("justpay has no documented refund API")
			}
		}
	}
	if !found {
		t.Fatal("justpay payment provider missing")
	}
}

func TestJustPayBaseConfigReadsJustPayEnv(t *testing.T) {
	t.Setenv("JUSTPAY_MERCHANT_SN", "JM")
	t.Setenv("JUSTPAY_API_SECRET", "js")
	t.Setenv("JUSTPAY_GATEWAY", "https://jp.test")
	t.Setenv("OCEAN_MERCHANT_SN", "OM")

	cfg := baseConfig(payaggplugin.Named("justpay"))
	if cfg.MerchantSn != "JM" || cfg.APISecret != "js" || cfg.Gateway != "https://jp.test" {
		t.Fatalf("got %#v", cfg)
	}
}
