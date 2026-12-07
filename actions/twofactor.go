package actions

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/rate"

	"app/internal/tenancy"
	"app/internal/totp"
	"app/models"
	"app/services"
)

const recoveryCodeCount = 8

// TwoFactorSetup is an authenticator secret and its recovery codes, shown to a
// user until they confirm a code from it. Nothing is stored on the account
// before then, so reopening the setup page shows the same secret and codes.
type TwoFactorSetup struct {
	Secret   string   `json:"secret"`
	Recovery []string `json:"recovery"`
}

func NewTwoFactorSetup() (TwoFactorSetup, error) {
	secret, err := totp.GenerateSecret()
	if err != nil {
		return TwoFactorSetup{}, err
	}
	recovery := make([]string, recoveryCodeCount)
	for i := range recovery {
		var b [5]byte
		if _, err := rand.Read(b[:]); err != nil {
			return TwoFactorSetup{}, err
		}
		recovery[i] = hex.EncodeToString(b[:])
	}
	return TwoFactorSetup{Secret: secret, Recovery: recovery}, nil
}

// ConfirmTwoFactor turns two-factor on with setup once code shows the user's
// authenticator holds its secret.
// A setup started before two-factor was turned on elsewhere can't replace the
// secret in use: changing it takes a code from it (DisableTwoFactor).
func ConfirmTwoFactor(ctx context.Context, user *models.User, setup TwoFactorSetup, code string) error {
	if user.HasTwoFactor() {
		return ErrTwoFactorEnabled
	}
	if setup.Secret == "" || !totp.Validate(setup.Secret, code, 1, date.Now(ctx)) {
		return errInvalidOTP
	}
	hashes := make([]string, len(setup.Recovery))
	for i, plain := range setup.Recovery {
		hashes[i] = hashRecovery(plain)
	}
	now := date.Now(ctx)
	if err := model.Update(ctx, user, db.Values{
		"two_factor_secret":         setup.Secret,
		"two_factor_recovery_codes": hashes,
		"two_factor_confirmed_at":   now,
	}); err != nil {
		return err
	}
	user.TwoFactorSecret = new(crypt.NewEncrypted(setup.Secret))
	user.TwoFactorRecoveryCodes = new(crypt.NewEncrypted(hashes))
	user.TwoFactorConfirmedAt = &now
	return nil
}

// DisableTwoFactor clears 2FA after verifying a code or recovery code.
func DisableTwoFactor(ctx context.Context, user *models.User, code string) error {
	if !user.HasTwoFactor() {
		return nil
	}
	if services.From(ctx).RequireTwoFactor() {
		return ErrTwoFactorRequired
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

// ErrTwoFactorRequired refuses what would leave an account without two-factor
// authentication, or let one without it in, while AUTH_REQUIRE_TWO_FACTOR is on.
var ErrTwoFactorRequired = errors.New("Two-factor authentication is required for every account.")

var ErrTwoFactorEnabled = errors.New("Two-factor authentication is already enabled.")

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
	if user.TwoFactorSecret == nil || user.TwoFactorSecret.Value == "" {
		return false, nil
	}
	key := tenancy.Key(ctx, "two-factor:"+strconv.FormatInt(user.ID, 10))
	if _, err := rate.Check(ctx, key, twoFactorLimit); err != nil {
		return false, err
	}
	ok := totp.Validate(user.TwoFactorSecret.Value, code, 1, date.Now(ctx))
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

func hashRecovery(code string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(code))))
	return hex.EncodeToString(sum[:])
}

func consumeRecoveryCode(ctx context.Context, user *models.User, code string) (bool, error) {
	if user.TwoFactorRecoveryCodes == nil || len(user.TwoFactorRecoveryCodes.Value) == 0 {
		return false, nil
	}
	hashes := append([]string{}, user.TwoFactorRecoveryCodes.Value...)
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
	if err := model.Update(ctx, user, db.Values{"two_factor_recovery_codes": hashes}); err != nil {
		return false, err
	}
	user.TwoFactorRecoveryCodes = new(crypt.NewEncrypted(hashes))
	return true, nil
}
