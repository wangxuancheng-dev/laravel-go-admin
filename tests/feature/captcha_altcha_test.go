package feature_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/internal/captcha"
)

var (
	altchaOn    = laraveltest.Env(map[string]string{"CAPTCHA_DRIVER": "altcha", "CAPTCHA_SECRET_KEY": "altcha-secret"})
	turnstileOn = laraveltest.Env(map[string]string{
		"CAPTCHA_DRIVER": "turnstile", "CAPTCHA_SITE_KEY": "site", "CAPTCHA_SECRET_KEY": "secret",
	})
)

func solveAltcha(t *testing.T, c captcha.Challenge) (string, int) {
	t.Helper()
	for n := 0; n <= c.MaxNumber; n++ {
		sum := sha256.Sum256([]byte(c.Salt + strconv.Itoa(n)))
		if hex.EncodeToString(sum[:]) == c.Challenge {
			return altchaToken(t, c, n), n
		}
	}
	t.Fatal("challenge has no solution")
	return "", 0
}

func altchaToken(t *testing.T, c captcha.Challenge, number int) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"algorithm": c.Algorithm, "challenge": c.Challenge, "number": number,
		"salt": c.Salt, "signature": c.Signature,
	})
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func TestTheLoginPageCarriesAnALTCHAChallengeAndNoOutsideHosts(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", altchaOn, laraveltest.Env(map[string]string{
		"APP_ENV": "production", "APP_DEBUG": "false", "APP_URL": "http://example.com",
		"CACHE_STORE": "database", "SESSION_DRIVER": "database", "METRICS_TOKEN": "test-metrics",
	}))

	res := client.Get("/login").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("captcha_enabled", true).Equals("captcha_driver", "altcha").Has("captcha_challenge").Etc()
	})
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self';") ||
		!strings.Contains(csp, "frame-src 'self';") {
		t.Errorf("CSP %q lets the login page load an outside captcha", csp)
	}
	// That policy blocks inline scripts, so the page must not have one.
	res.AssertDontSee("<script>").AssertSee(`<script src="/theme.js">`)
}

func TestSignInAsksForALTCHASignedWithAPP_KEYWhenNothingIsConfigured(t *testing.T) {
	t.Parallel()
	appKey := "base64:MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="
	client, admin := seeded(t, "admin@example.com", laraveltest.Env(map[string]string{
		"APP_KEY": appKey, "CAPTCHA_DRIVER": "", "CAPTCHA_SITE_KEY": "", "CAPTCHA_SECRET_KEY": "",
	}))
	secret := captcha.ConfigFromEnv(config.NewEnv(map[string]string{"APP_KEY": appKey})).SecretKey

	client.Get("/login").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("captcha_enabled", true).Equals("captcha_driver", "altcha").Has("captcha_challenge").Etc()
	})
	login := map[string]any{"email": "admin@example.com", "password": "Admin123"}
	client.PostJSON("/login", login).AssertInvalid("captcha_token").AssertGuest()

	login["captcha_token"], _ = solveAltcha(t, captcha.NewChallenge(client.Context(), secret))
	client.PostJSON("/login", login).AssertRedirect("/admin/dashboard").AssertAuthenticatedAs(&admin)
}

func TestASolvedALTCHASignsInOnceAndCannotBeReplayed(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", altchaOn)
	token, _ := solveAltcha(t, captcha.NewChallenge(client.Context(), "altcha-secret"))
	login := map[string]any{"email": "admin@example.com", "password": "Admin123", "captcha_token": token}

	client.PostJSON("/login", login).AssertRedirect("/admin/dashboard").AssertAuthenticatedAs(&admin)
	client.NewBrowser().PostJSON("/login", login).
		AssertInvalidMessage("captcha_token", "Captcha verification failed.").AssertGuest()
}

func TestASolvedALTCHASpentInOneTenantFailsInEveryOtherConsole(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", altchaOn, tenancyOn, tenantStorage(t))
	provisionAcme(t, client)
	token, _ := solveAltcha(t, captcha.NewChallenge(client.Context(), "altcha-secret"))
	login := map[string]any{"email": "owner@acme.test", "password": "wrong", "captcha_token": token}

	client.NewBrowser().PostJSON(acmeURL+"/login", login).AssertInvalid("email").AssertValid("captcha_token")
	client.NewBrowser().PostJSON(platformURL+"/login", login).
		AssertInvalidMessage("captcha_token", "Captcha verification failed.")
}

func TestALTCHARejectsMissingWrongForgedAndExpiredSolutions(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", altchaOn)
	challenge := captcha.NewChallenge(client.Context(), "altcha-secret")
	good, number := solveAltcha(t, challenge)
	forged := captcha.NewChallenge(client.Context(), "someone-elses-secret")
	forgedToken, _ := solveAltcha(t, forged)

	for name, token := range map[string]string{
		"missing":   "",
		"garbage":   "not-base64!",
		"wrong":     altchaToken(t, challenge, (number+1)%(challenge.MaxNumber+1)),
		"forged":    forgedToken,
		"too large": altchaToken(t, challenge, challenge.MaxNumber+1),
	} {
		t.Run(name, func(t *testing.T) {
			client.PostJSON("/login", map[string]any{
				"email": "admin@example.com", "password": "Admin123", "captcha_token": token,
			}).AssertInvalidMessage("captcha_token", "Captcha verification failed.").AssertGuest()
		})
	}

	client.Travel(2 * time.Hour)
	client.PostJSON("/login", map[string]any{
		"email": "admin@example.com", "password": "Admin123", "captcha_token": good,
	}).AssertInvalidMessage("captcha_token", "Captcha verification failed.").AssertGuest()
}
