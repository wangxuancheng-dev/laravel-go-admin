package pwned

import (
	"crypto/sha1"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

func TestCompromisedMatchesRangeResponse(t *testing.T) {
	password := "Password123"
	sum := sha1.Sum([]byte(password))
	hash := strings.ToUpper(hex.EncodeToString(sum[:]))
	prefix, suffix := hash[:5], hash[5:]

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Add-Padding") != "true" {
			t.Errorf("missing Add-Padding")
		}
		if r.URL.Path != "/range/"+prefix {
			w.WriteHeader(http.StatusOK)
			return
		}
		_, _ = w.Write([]byte(suffix + ":12\nABCDEF0123456789ABCDEF0123456789ABCD:1\n"))
	}))
	t.Cleanup(srv.Close)

	ApplyEnv(config.NewEnv(map[string]string{
		"PASSWORD_BREACH_CHECK": "hibp",
		"PASSWORD_BREACH_URL":   srv.URL,
	}))
	t.Cleanup(func() {
		ApplyEnv(config.NewEnv(map[string]string{"PASSWORD_BREACH_CHECK": "off"}))
	})

	ok, err := Compromised(t.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected compromised")
	}
	ok, err = Compromised(t.Context(), "UniqPass99!")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("expected clean password")
	}
}

func TestNotBreachedRule(t *testing.T) {
	password := "Password123"
	sum := sha1.Sum([]byte(password))
	hash := strings.ToUpper(hex.EncodeToString(sum[:]))
	suffix := hash[5:]

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(suffix + ":1\n"))
	}))
	t.Cleanup(srv.Close)
	ApplyEnv(config.NewEnv(map[string]string{
		"PASSWORD_BREACH_CHECK": "hibp",
		"PASSWORD_BREACH_URL":   srv.URL,
	}))
	t.Cleanup(func() {
		ApplyEnv(config.NewEnv(map[string]string{"PASSWORD_BREACH_CHECK": "off"}))
	})

	type form struct {
		Password string `json:"password"`
	}
	f := form{Password: password}
	errs, err := validation.Validate(t.Context(), &f, rule.Field(&f.Password, NotBreached))
	if err != nil {
		t.Fatal(err)
	}
	if len(errs) == 0 {
		t.Fatal("expected breach failure")
	}

	ApplyEnv(config.NewEnv(map[string]string{"PASSWORD_BREACH_CHECK": "off"}))
	f = form{Password: password}
	errs, err = validation.Validate(t.Context(), &f, rule.Field(&f.Password, NotBreached))
	if err != nil {
		t.Fatal(err)
	}
	if len(errs) != 0 {
		t.Fatalf("off mode should skip: %#v", errs)
	}
}

func TestCompromisedDoesNotFollowRedirects(t *testing.T) {
	password := "RedirectTrap1"
	sum := sha1.Sum([]byte(password))
	hash := strings.ToUpper(hex.EncodeToString(sum[:]))
	prefix := hash[:5]

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/range/"+prefix {
			http.Redirect(w, r, "http://127.0.0.1/secret", http.StatusFound)
			return
		}
		t.Fatalf("followed redirect to %s", r.URL.Path)
	}))
	t.Cleanup(srv.Close)
	ApplyEnv(config.NewEnv(map[string]string{
		"PASSWORD_BREACH_CHECK": "hibp",
		"PASSWORD_BREACH_URL":   srv.URL,
	}))
	t.Cleanup(func() {
		ApplyEnv(config.NewEnv(map[string]string{"PASSWORD_BREACH_CHECK": "off"}))
	})

	_, err := Compromised(t.Context(), password)
	if err == nil {
		t.Fatal("expected error on redirect response")
	}
}
