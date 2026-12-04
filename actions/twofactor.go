package actions

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/rate"

	"app/internal/tenancy"
	"app/internal/totp"
	"app/models"
)

const recoveryCodeCount = 8

// BeginTwoFactor creates a pending secret (not confirmed) and returns otpauth URI + recovery codes (plaintext once).
func BeginTwoFactor(ctx context.Context, user *models.User, issuer string) (secret, uri string, recovery []string, err error) {
	secret, err = totp.GenerateSecret()
	if err != nil {
		return "", "", nil, err
	}
	recovery, hashes, err := newRecoveryCodes()
	if err != nil {
		return "", "", nil, err
	}
	raw, err := json.Marshal(hashes)
	if err != nil {
		return "", "", nil, err
	}
	codes := string(raw)
	if err := model.Update(ctx, user, db.Values{
		"two_factor_secret":         secret,
		"two_factor_recovery_codes": codes,
		"two_factor_confirmed_at":   nil,
	}); err != nil {
		return "", "", nil, err
	}
	user.TwoFactorSecret = &secret
	user.TwoFactorRecoveryCodes = &codes
	user.TwoFactorConfirmedAt = nil
	return secret, totp.ProvisioningURI(secret, user.Email, issuer), recovery, nil
}

// ConfirmTwoFactor marks 2FA active after a valid TOTP code.
func ConfirmTwoFactor(ctx context.Context, user *models.User, code string) error {
	if user.TwoFactorSecret == nil || *user.TwoFactorSecret == "" {
		return fmt.Errorf("two-factor setup has not been started")
	}
	if !totp.Validate(*user.TwoFactorSecret, code, 1, date.Now(ctx)) {
		return errInvalidOTP
	}
	now := date.Now(ctx)
	if err := model.Update(ctx, user, db.Values{"two_factor_confirmed_at": now}); err != nil {
		return err
	}
	user.TwoFactorConfirmedAt = &now
	return nil
}

// DisableTwoFactor clears 2FA after verifying a code or recovery code.
func DisableTwoFactor(ctx context.Context, user *models.User, code string) error {
	if !user.HasTwoFactor() {
		return nil
	}
	ok, err := VerifyTwoFactor(ctx, user, code)
	if err != nil {
		return err
	}
	if !ok {
		return errInvalidOTP
	}
	return ClearTwoFactor(ctx, user)
}

// ClearTwoFactor removes 2FA without requiring a code (admin recovery).
func ClearTwoFactor(ctx context.Context, user *models.User) error {
	if err := model.Update(ctx, user, db.Values{
		"two_factor_secret":         nil,
		"two_factor_recovery_codes": nil,
		"two_factor_confirmed_at":   nil,
	}); err != nil {
		return err
	}
	user.TwoFactorSecret = nil
	user.TwoFactorRecoveryCodes = nil
	user.TwoFactorConfirmedAt = nil
	return nil
}

// twoFactorLimit caps code guesses per account, wherever they come from (login
// challenge, API token issue, disable), so a six-digit code can't be brute forced.
var twoFactorLimit = rate.PerMinute(5)

// VerifyTwoFactor accepts a TOTP or recovery code. Consumed recovery codes are
// removed. Too many wrong codes return a *rate.TooManyAttemptsError.
func VerifyTwoFactor(ctx context.Context, user *models.User, code string) (bool, error) {
	if user.TwoFactorSecret == nil || *user.TwoFactorSecret == "" {
		return false, nil
	}
	key := tenancy.Key(ctx, "two-factor:"+strconv.FormatInt(user.ID, 10))
	if _, err := rate.Check(ctx, key, twoFactorLimit); err != nil {
		return false, err
	}
	ok := totp.Validate(*user.TwoFactorSecret, code, 1, date.Now(ctx))
	if !ok {
		var err error
		if ok, err = consumeRecoveryCode(ctx, user, code); err != nil {
			return false, err
		}
	}
	if !ok {
		return false, rate.Hit(ctx, key, twoFactorLimit)
	}
	_ = rate.Clear(ctx, key)
	return true, nil
}

var errInvalidOTP = invalidOTP{}

type invalidOTP struct{}

func (invalidOTP) Error() string { return "The authentication code is invalid." }

func IsInvalidOTP(err error) bool {
	_, ok := err.(invalidOTP)
	return ok
}

func newRecoveryCodes() (plain []string, hashes []string, err error) {
	plain = make([]string, recoveryCodeCount)
	hashes = make([]string, recoveryCodeCount)
	for i := range plain {
		var b [5]byte
		if _, err := rand.Read(b[:]); err != nil {
			return nil, nil, err
		}
		plain[i] = strings.ToLower(hex.EncodeToString(b[:]))
		hashes[i] = hashRecovery(plain[i])
	}
	return plain, hashes, nil
}

func hashRecovery(code string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(code))))
	return hex.EncodeToString(sum[:])
}

func consumeRecoveryCode(ctx context.Context, user *models.User, code string) (bool, error) {
	if user.TwoFactorRecoveryCodes == nil || *user.TwoFactorRecoveryCodes == "" {
		return false, nil
	}
	var hashes []string
	if err := json.Unmarshal([]byte(*user.TwoFactorRecoveryCodes), &hashes); err != nil {
		return false, err
	}
	want := hashRecovery(code)
	found := -1
	for i, h := range hashes {
		if h == want {
			found = i
			break
		}
	}
	if found < 0 {
		return false, nil
	}
	hashes = append(hashes[:found], hashes[found+1:]...)
	raw, err := json.Marshal(hashes)
	if err != nil {
		return false, err
	}
	s := string(raw)
	if err := model.Update(ctx, user, db.Values{"two_factor_recovery_codes": s}); err != nil {
		return false, err
	}
	user.TwoFactorRecoveryCodes = &s
	return true, nil
}
