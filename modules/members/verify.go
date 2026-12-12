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
	memberVerifyLifetime     = 24 * time.Hour
	memberVerifyResendWindow = time.Minute
	invalidMemberVerifyToken = "This verification link is invalid."
)

type memberVerifyEntry struct {
	Hash    string `json:"hash"`
	Created int64  `json:"created"`
}

// SendVerificationLink queues a verification email for the member.
func SendVerificationLink(ctx context.Context, member *Member) error {
	if member == nil || member.Email == "" || member.emailVerified() {
		return nil
	}
	store := tenancy.Cache(ctx)
	key := memberVerifyKey(member.ID)
	entry, ok, err := store.Get[memberVerifyEntry](ctx, key)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	if ok && now.Sub(time.UnixMilli(entry.Created)) < memberVerifyResendWindow {
		return nil
	}

	token := str.Random(64)
	email := strings.ToLower(strings.TrimSpace(member.Email))
	link, err := urls.Route(ctx, "public.members.verification.verify", "token", token, "email", email)
	if err != nil {
		return err
	}
	if err := store.Put(ctx, key, memberVerifyEntry{Hash: memberVerifyHash(token, email), Created: now.UnixMilli()}, memberVerifyLifetime); err != nil {
		return err
	}
	if err := queueMemberVerify(ctx, email, link); err != nil {
		_ = store.Forget(ctx, key)
		return err
	}
	return nil
}

// MarkEmailVerified spends the token and sets email_verified_at.
func MarkEmailVerified(ctx context.Context, email, token string) (*Member, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	member, err := findForLogin(ctx, email)
	if err != nil {
		return nil, err
	}
	if member == nil {
		return nil, invalidMemberVerify()
	}
	if member.emailVerified() {
		return member, nil
	}

	store := tenancy.Cache(ctx)
	key := memberVerifyKey(member.ID)
	entry, ok, err := store.Get[memberVerifyEntry](ctx, key)
	if err != nil {
		return nil, err
	}
	if !ok || entry.Hash == "" || subtle.ConstantTimeCompare([]byte(entry.Hash), []byte(memberVerifyHash(token, email))) != 1 {
		return nil, invalidMemberVerify()
	}
	spent, err := store.CompareAndSwap(ctx, key, entry, memberVerifyEntry{}, memberVerifyResendWindow)
	if err != nil {
		return nil, err
	}
	if !spent {
		return nil, invalidMemberVerify()
	}
	now := date.Now(ctx)
	if err := model.Update(ctx, member, db.Values{"email_verified_at": now}); err != nil {
		return nil, err
	}
	member.EmailVerifiedAt = &now
	return member, nil
}

func queueMemberVerify(ctx context.Context, email, link string) error {
	sender := mails.SenderFor(ctx)
	mailer := mails.Mailer(ctx).To(mail.Addr(email))
	message, err := mailer.Render(ctx, auth.VerificationEmail{URL: link})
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

func memberVerifyKey(memberID int64) string {
	return "member_email_verify:" + strconv.FormatInt(memberID, 10)
}

func memberVerifyHash(token, email string) string {
	sum := sha256.Sum256([]byte(token + "\n" + email))
	return hex.EncodeToString(sum[:])
}

func invalidMemberVerify() error {
	return &web.InputError{Fields: validation.Errors{{Field: "email", Messages: []string{invalidMemberVerifyToken}}}}
}
