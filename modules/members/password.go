package members

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/internal/tenancy"
	"app/mails"
)

const (
	memberResetLifetime     = time.Hour
	memberResetResendWindow = time.Minute
	invalidMemberResetToken = "This password reset token is invalid."
)

type memberResetEntry struct {
	Hash    string `json:"hash"`
	Created int64  `json:"created"`
}

// SendPasswordResetLink queues a reset email when the email belongs to an
// active member with a password. Unknown addresses and resends within a minute
// are silent so the response never reveals whether an account exists.
func SendPasswordResetLink(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	member, err := findForLogin(ctx, email)
	if err != nil || member == nil {
		return err
	}

	store := tenancy.Cache(ctx)
	key := memberResetKey(member.ID)
	entry, ok, err := store.Get[memberResetEntry](ctx, key)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	if ok && now.Sub(time.UnixMilli(entry.Created)) < memberResetResendWindow {
		return nil
	}

	token := str.Random(64)
	link, err := urls.Route(ctx, "public.members.password.reset", "token", token, "email", email)
	if err != nil {
		return err
	}
	if err := store.Put(ctx, key, memberResetEntry{Hash: memberResetHash(token, email), Created: now.UnixMilli()}, memberResetLifetime); err != nil {
		return err
	}
	if err := queueMemberReset(ctx, email, link); err != nil {
		_ = store.Forget(ctx, key)
		return err
	}
	return nil
}

// ResetPassword spends the token and sets a new password. The caller should
// sign the member in or send them to login; other device sessions drop via the
// password fingerprint on LoadSession.
func ResetPassword(ctx context.Context, email, token, password string) (*Member, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	member, err := findForLogin(ctx, email)
	if err != nil {
		return nil, err
	}
	if member == nil {
		return nil, invalidMemberReset()
	}

	store := tenancy.Cache(ctx)
	key := memberResetKey(member.ID)
	entry, ok, err := store.Get[memberResetEntry](ctx, key)
	if err != nil {
		return nil, err
	}
	if !ok || entry.Hash == "" || subtle.ConstantTimeCompare([]byte(entry.Hash), []byte(memberResetHash(token, email))) != 1 {
		return nil, invalidMemberReset()
	}

	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return nil, err
	}
	spent, err := store.CompareAndSwap(ctx, key, entry, memberResetEntry{}, memberResetResendWindow)
	if err != nil {
		return nil, err
	}
	if !spent {
		return nil, invalidMemberReset()
	}
	if err := model.Update(ctx, member, db.Values{"password": hashed}); err != nil {
		return nil, err
	}
	member.Password = hashed
	return member, nil
}

func queueMemberReset(ctx context.Context, email, link string) error {
	sender := mails.SenderFor(ctx)
	mailer := mails.Mailer(ctx).To(mail.Addr(email))
	message, err := mailer.Render(ctx, auth.ResetPasswordEmail{URL: link})
	if err != nil {
		return err
	}
	if sender.From.Email != "" {
		message.From = sender.From
	}
	if len(sender.ReplyTo) > 0 {
		message.ReplyTo = sender.ReplyTo
	}
	return mailer.QueueEmail(ctx, message)
}

func memberResetKey(memberID int64) string {
	return "member_password_reset:" + strconv.FormatInt(memberID, 10)
}

func memberResetHash(token, email string) string {
	sum := sha256.Sum256([]byte(token + "\n" + email))
	return hex.EncodeToString(sum[:])
}

func invalidMemberReset() error {
	return &web.InputError{Fields: validation.Errors{{Field: "email", Messages: []string{invalidMemberResetToken}}}}
}
