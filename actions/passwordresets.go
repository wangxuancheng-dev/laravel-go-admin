package actions

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/internal/tenancy"
	"app/mails"
	"app/models"
)

// Password resets replace auth.SendResetLink and auth.ResetPassword. Those
// keep the token under "password_reset:web:{user id}" in the shared cache, so
// user 1 of one tenant asking for a link wiped out the pending link of user 1
// in every other tenant. Here the token lives in tenancy.Cache.
const (
	resetLifetime     = time.Hour
	resetResendWindow = time.Minute
	invalidResetToken = "This password reset token is invalid."
)

type resetEntry struct {
	Hash    string `json:"hash"`
	Created int64  `json:"created"`
}

// SendPasswordResetLink queues a reset email to the account matching email.
// Unknown emails and repeats within a minute do nothing, so the response
// never tells whether an account exists.
func SendPasswordResetLink(ctx context.Context, email string) error {
	user, err := model.Query[models.User]().WhereNull("deleted_at").Where("email", "=", email).First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	store := tenancy.Cache(ctx)
	key := resetKey(user.ID)
	entry, ok, err := store.Get[resetEntry](ctx, key)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	if ok && now.Sub(time.UnixMilli(entry.Created)) < resetResendWindow {
		return nil
	}

	token := str.Random(64)
	link, err := urls.Route(ctx, "password.reset", "token", token, "email", email)
	if err != nil {
		return err
	}
	if err := store.Put(ctx, key, resetEntry{Hash: resetHash(token, email), Created: now.UnixMilli()}, resetLifetime); err != nil {
		return err
	}
	if err := mails.SenderFor(ctx).Queue(ctx, &user, mails.ResetPassword(ctx, link, int(resetLifetime.Minutes()))); err != nil {
		_ = store.Forget(ctx, key)
		return err
	}
	return nil
}

// ResetPassword spends the token for email and sets password. It clears the
// remember token too, so a stolen "remember me" cookie stops working; the
// caller signs out the user's other sessions.
func ResetPassword(ctx context.Context, email, token, password string) (*models.User, error) {
	user, err := model.Query[models.User]().WhereNull("deleted_at").Where("email", "=", email).First(ctx)
	if db.IsNotFound(err) {
		return nil, invalidReset()
	}
	if err != nil {
		return nil, err
	}

	store := tenancy.Cache(ctx)
	key := resetKey(user.ID)
	entry, ok, err := store.Get[resetEntry](ctx, key)
	if err != nil {
		return nil, err
	}
	if !ok || entry.Hash == "" || subtle.ConstantTimeCompare([]byte(entry.Hash), []byte(resetHash(token, email))) != 1 {
		return nil, invalidReset()
	}

	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return nil, err
	}
	// Of two requests holding the same token, only the one that spends it goes on.
	spent, err := store.CompareAndSwap(ctx, key, entry, resetEntry{}, resetResendWindow)
	if err != nil {
		return nil, err
	}
	if !spent {
		return nil, invalidReset()
	}
	if err := model.Update(ctx, &user, db.Values{"password": hashed, "remember_token": nil}); err != nil {
		return nil, err
	}
	// Password change already invalidates session fingerprints; still drop
	// bearer tokens so an attacker who minted an API key loses access too.
	if err := RevokeAPIAccess(ctx, user.ID); err != nil {
		return nil, err
	}
	return &user, nil
}

func resetKey(userID int64) string {
	return "password_reset:" + strconv.FormatInt(userID, 10)
}

// resetHash binds the token to the email it was sent to; the cache never
// holds the token itself.
func resetHash(token, email string) string {
	sum := sha256.Sum256([]byte(token + "\n" + email))
	return hex.EncodeToString(sum[:])
}

func invalidReset() error {
	return &web.InputError{Fields: validation.Errors{{Field: "email", Messages: []string{invalidResetToken}}}}
}
