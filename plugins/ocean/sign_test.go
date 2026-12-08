package ocean

import "testing"

func TestSignSortedMD5MatchesDocExampleShape(t *testing.T) {
	params := map[string]string{
		"amount":     "100",
		"merchantSn": "M001",
		"timestamp":  "123",
		"sign":       "ignore",
		"empty":      "",
	}
	got := SignSortedMD5(params, "secret")
	want := SignSortedMD5(map[string]string{
		"amount":     "100",
		"merchantSn": "M001",
		"timestamp":  "123",
	}, "secret")
	if got != want || len(got) != 32 {
		t.Fatalf("sign=%q", got)
	}
	if !VerifySortedMD5(params, "secret", got) {
		t.Fatal("verify failed")
	}
	if VerifySortedMD5(params, "secret", "deadbeef") {
		t.Fatal("expected mismatch")
	}
}
