package middleware

import "testing"

func TestParseTrustedProxies(t *testing.T) {
	if got := ParseTrustedProxies(""); got != nil {
		t.Fatalf("empty: got %#v", got)
	}
	got := ParseTrustedProxies(" 10.0.0.0/8 , 172.16.0.0/12, ,* ")
	want := []string{"10.0.0.0/8", "172.16.0.0/12", "*"}
	if len(got) != len(want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %#v want %#v", got, want)
		}
	}
}
