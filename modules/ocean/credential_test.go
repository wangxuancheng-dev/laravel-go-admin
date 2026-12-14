package ocean

import (
	"testing"

	oceanplugin "plugins/ocean"
)

func TestOceanMapCredential(t *testing.T) {
	t.Parallel()
	out := oceanplugin.MapCredential(map[string]string{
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

func TestOceanApplyParams(t *testing.T) {
	t.Parallel()
	cfg := oceanplugin.ApplyParams(oceanplugin.DefaultConfig(), map[string]string{
		"ocean_merchant_sn": "OM",
		"ocean_api_secret":  "os",
		"ocean_gateway":     "https://ocean.test/",
	})
	if cfg.MerchantSn != "OM" || cfg.APISecret != "os" || cfg.Gateway != "https://ocean.test" {
		t.Fatalf("got %#v", cfg)
	}
}
