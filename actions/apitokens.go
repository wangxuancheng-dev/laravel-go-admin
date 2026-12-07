package actions

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/str"

	"app/internal/softdelete"
	"app/models"
	"app/services"
)

const tokenBytes = 40

type IssueTokenInput struct {
	Email     string
	Password  string
	Name      string
	ExpiresIn int // seconds; 0 means no expiry
	OTP       string
}

// IssueToken verifies email/password (and TOTP when enabled) and creates a personal access token.
// The plain token is returned only once.
func IssueToken(ctx context.Context, in IssueTokenInput) (plain string, token models.PersonalAccessToken, err error) {
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).WhereNull("disabled_at").Where("email", "=", in.Email).First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return "", models.PersonalAccessToken{}, errBadCredentials
		}
		return "", models.PersonalAccessToken{}, err
	}
	if !hash.Check(in.Password, user.Password) {
		return "", models.PersonalAccessToken{}, errBadCredentials
	}
	if user.EmailVerifiedAt == nil {
		return "", models.PersonalAccessToken{}, errUnverifiedEmail
	}
	if !user.HasTwoFactor() && services.From(ctx).RequireTwoFactor() {
		return "", models.PersonalAccessToken{}, ErrTwoFactorRequired
	}
	if user.HasTwoFactor() {
		ok, vErr := VerifyTwoFactor(ctx, &user, in.OTP)
		if vErr != nil {
			return "", models.PersonalAccessToken{}, vErr
		}
		if !ok {
			return "", models.PersonalAccessToken{}, errInvalidOTP
		}
	}

	name := in.Name
	if name == "" {
		name = "api"
	}

	plain = str.Random(tokenBytes)
	token = models.PersonalAccessToken{
		UserID:    user.ID,
		Name:      name,
		TokenHash: HashToken(plain),
	}
	if in.ExpiresIn > 0 {
		exp := date.Now(ctx).Add(time.Duration(in.ExpiresIn) * time.Second)
		token.ExpiresAt = &exp
	}
	if err := model.Create(ctx, &token); err != nil {
		return "", models.PersonalAccessToken{}, err
	}
	return plain, token, nil
}

// IssueTokenForUser creates a token for an already-authenticated/authorized user.
func IssueTokenForUser(ctx context.Context, userID int64, name string, expiresIn int) (plain string, token models.PersonalAccessToken, err error) {
	if name == "" {
		name = "api"
	}
	plain = str.Random(tokenBytes)
	token = models.PersonalAccessToken{
		UserID:    userID,
		Name:      name,
		TokenHash: HashToken(plain),
	}
	if expiresIn > 0 {
		exp := date.Now(ctx).Add(time.Duration(expiresIn) * time.Second)
		token.ExpiresAt = &exp
	}
	if err := model.Create(ctx, &token); err != nil {
		return "", models.PersonalAccessToken{}, err
	}
	return plain, token, nil
}

// ListTokensForUser returns the caller's tokens (hashes omitted via json:"-").
func ListTokensForUser(ctx context.Context, userID int64) ([]models.PersonalAccessToken, error) {
	return model.Query[models.PersonalAccessToken]().
		Where("user_id", "=", userID).
		OrderByDesc("id").
		Get(ctx)
}

// RevokeTokenForUser deletes a token owned by userID.
func RevokeTokenForUser(ctx context.Context, userID, tokenID int64) error {
	token, err := model.Query[models.PersonalAccessToken]().
		Where("user_id", "=", userID).
		Where("id", "=", tokenID).
		First(ctx)
	if err != nil {
		return err
	}
	return model.Delete(ctx, &token)
}

// HashToken returns the SHA-256 hex digest stored in personal_access_tokens.
func HashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// FindUserByPlainToken resolves a bearer token to its user, or nil when missing/expired.
func FindUserByPlainToken(ctx context.Context, plain string) (*models.User, *models.PersonalAccessToken, error) {
	if plain == "" {
		return nil, nil, nil
	}

	token, err := model.Query[models.PersonalAccessToken]().Where("token_hash", "=", HashToken(plain)).First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	if token.ExpiresAt != nil && !token.ExpiresAt.After(date.Now(ctx)) {
		return nil, nil, nil
	}

	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).WhereNull("disabled_at").Find(ctx, token.UserID)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	return &user, &token, nil
}

// TouchTokenLastUsed updates last_used_at for an authenticated token.
func TouchTokenLastUsed(ctx context.Context, token *models.PersonalAccessToken) error {
	now := date.Now(ctx)
	return model.Update(ctx, token, db.Values{"last_used_at": now})
}

// RevokeTokenByPlain deletes the token matching the bearer string.
func RevokeTokenByPlain(ctx context.Context, plain string) error {
	token, err := model.Query[models.PersonalAccessToken]().Where("token_hash", "=", HashToken(plain)).First(ctx)
	if err != nil {
		return err
	}
	return model.Delete(ctx, &token)
}

// ErrBadCredentials is returned when email/password do not match.
var errBadCredentials = errors.New("bad credentials")

var errUnverifiedEmail = errors.New("email not verified")

// IsBadCredentials reports whether err is a failed API token login.
func IsBadCredentials(err error) bool {
	return errors.Is(err, errBadCredentials)
}

// IsUnverifiedEmail reports whether token issue was refused for an unverified address.
func IsUnverifiedEmail(err error) bool {
	return errors.Is(err, errUnverifiedEmail)
}
