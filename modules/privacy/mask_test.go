package privacy

import "testing"

func TestMasks(t *testing.T) {
	for _, tc := range []struct {
		mask     func(string) string
		in, want string
	}{
		{Phone, "", ""},
		{Phone, "12345", "****"},
		{Phone, "13812345678", "138****5678"},
		{Phone, "+8613812345678", "+86138****5678"},
		{Email, "", ""},
		{Email, "jane@example.com", "j****@example.com"},
		{Email, "j@example.com", "****@example.com"},
		{Email, "not an email", "****"},
		{Account, "", ""},
		{Account, "999", "****"},
		{Account, "6222021234567890", "****7890"},
		{Text, "ICBC, Li Lei, 6222 0212 3456 7890, pay by 2026", "ICBC, Li Lei, ****7890, pay by 2026"},
	} {
		if got := tc.mask(tc.in); got != tc.want {
			t.Errorf("mask(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestKeepTellsAnUntouchedMaskFromANewValue(t *testing.T) {
	for sent, want := range map[string]string{"138****5678": "13812345678", "": "", "13900000000": "13900000000"} {
		if got := Keep(sent, "13812345678", Phone); got != want {
			t.Errorf("Keep(%q) = %q, want %q", sent, got, want)
		}
	}
}
