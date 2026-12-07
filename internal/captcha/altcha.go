package captcha

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	mathrand "math/rand/v2"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"

	"app/internal/tenancy"
)

// The ALTCHA proof of work: the browser searches 0..altchaMaxNumber for the
// number whose SHA-256 with the salt gives the challenge. The search is cheap
// for one sign-in and adds up only for scripts making many; the login lockout
// and rate limits still do the heavy lifting.
const (
	altchaAlgorithm = "SHA-256"
	altchaMaxNumber = 100_000
	altchaLifetime  = time.Hour
)

// Challenge is an ALTCHA challenge, signed so the server keeps no state until
// it is solved.
type Challenge struct {
	Algorithm string `json:"algorithm"`
	Challenge string `json:"challenge"`
	MaxNumber int    `json:"maxnumber"`
	Salt      string `json:"salt"`
	Signature string `json:"signature"`
}

type altchaSolution struct {
	Algorithm string `json:"algorithm"`
	Challenge string `json:"challenge"`
	Number    int    `json:"number"`
	Salt      string `json:"salt"`
	Signature string `json:"signature"`
}

// NewChallenge issues a challenge that expires after altchaLifetime.
func NewChallenge(ctx context.Context, secret string) Challenge {
	expires := date.Now(ctx).Add(altchaLifetime).Unix()
	salt := strings.ToLower(rand.Text()) + "?expires=" + strconv.FormatInt(expires, 10)
	number := mathrand.IntN(altchaMaxNumber + 1)
	challenge := altchaHash(salt, number)
	return Challenge{
		Algorithm: altchaAlgorithm,
		Challenge: challenge,
		MaxNumber: altchaMaxNumber,
		Salt:      salt,
		Signature: altchaSign(secret, challenge),
	}
}

// verifyALTCHA accepts a base64 JSON solution once: a solved challenge is
// remembered until it expires, so a captured token can't be replayed.
func verifyALTCHA(ctx context.Context, secret, token string) error {
	raw, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		return ErrFailed
	}
	var s altchaSolution
	if err := json.Unmarshal(raw, &s); err != nil {
		return ErrFailed
	}
	if s.Algorithm != altchaAlgorithm || s.Number < 0 || s.Number > altchaMaxNumber {
		return ErrFailed
	}
	if !hmac.Equal([]byte(s.Signature), []byte(altchaSign(secret, s.Challenge))) ||
		!hmac.Equal([]byte(s.Challenge), []byte(altchaHash(s.Salt, s.Number))) {
		return ErrFailed
	}
	expires, ok := saltExpiry(s.Salt)
	left := expires.Sub(date.Now(ctx))
	if !ok || left <= 0 {
		return ErrFailed
	}
	// One secret signs challenges for every tenant, so the spent list is shared
	// too; a tenant-scoped one would let a token pass once per tenant.
	first, err := tenancy.SharedCache(ctx).Add(ctx, "captcha:altcha:"+s.Signature, true, left)
	if err != nil {
		slog.WarnContext(ctx, "ALTCHA solution couldn't be recorded as spent.", "error", err)
		return ErrUnavailable
	}
	if !first {
		return ErrFailed
	}
	return nil
}

func saltExpiry(salt string) (time.Time, bool) {
	_, query, found := strings.Cut(salt, "?")
	if !found {
		return time.Time{}, false
	}
	params, err := url.ParseQuery(query)
	if err != nil {
		return time.Time{}, false
	}
	unix, err := strconv.ParseInt(params.Get("expires"), 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(unix, 0), true
}

func altchaHash(salt string, number int) string {
	sum := sha256.Sum256([]byte(salt + strconv.Itoa(number)))
	return hex.EncodeToString(sum[:])
}

func altchaSign(secret, challenge string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(challenge))
	return hex.EncodeToString(mac.Sum(nil))
}
