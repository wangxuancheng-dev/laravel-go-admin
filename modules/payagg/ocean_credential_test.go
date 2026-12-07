package payagg

import "testing"

func TestMapOceanCredential(t *testing.T) {
	out := mapOceanCredential(map[string]string{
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
