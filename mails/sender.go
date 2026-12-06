// Package mails holds what the app's email shares: who it comes from.
package mails

import (
	"context"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/mail"
	"go.laravel.com/web"

	"app/internal/tenancy"
	"app/models"
	"app/modules/settings"
)

// Sender is who a workspace's email comes from: the platform's address
// (MAIL_FROM_ADDRESS, which the mail provider has verified) under the
// workspace's site name, with replies going to its support email. The zero
// Sender leaves the defaults.
type Sender struct {
	From    mail.Address
	ReplyTo []mail.Address
}

// SenderFor returns the sender of ctx's workspace. Platform email, and a
// workspace that set neither field, keep the defaults.
func SenderFor(ctx context.Context) Sender {
	if !tenancy.OnTenantDatabase(ctx) {
		return Sender{}
	}
	values, err := settings.Map(ctx)
	if err != nil {
		return Sender{}
	}

	name := headerSafe(values[settings.KeySiteName])
	support := strings.TrimSpace(values[settings.KeySupportEmail])
	var s Sender
	if name != "" {
		s.From = mail.Address{Name: name, Email: config.From(ctx).Mail.FromAddress}
	}
	if support != "" {
		s.ReplyTo = []mail.Address{{Name: name, Email: support}}
	}
	return s
}

// Queue queues mailable, which must not name its own sender (such as the
// auth emails), to user from s. It renders the email and sets the sender on
// it, rather than wrapping mailable, so the queued email keeps mailable's type.
func (s Sender) Queue(ctx context.Context, user *models.User, mailable mail.Mailable) error {
	mailer := Mailer(ctx).To(user)
	email, err := mailer.Render(ctx, mailable)
	if err != nil {
		return err
	}
	if s.From.Email != "" {
		email.From = s.From
	}
	if len(s.ReplyTo) > 0 {
		email.ReplyTo = s.ReplyTo
	}
	return mailer.QueueEmail(ctx, email)
}

func headerSafe(name string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(name))
}

// Send sends message to user now, from s, through ctx's mailer.
func (s Sender) Send(ctx context.Context, user *models.User, message mail.Message) error {
	if s.From.Email != "" {
		message.From = s.From
	}
	if len(s.ReplyTo) > 0 {
		message.ReplyTo = s.ReplyTo
	}
	return Mailer(ctx).To(user).Send(ctx, message)
}

// SendVerificationLink queues the verification email, as
// auth.SendVerificationLink does, from the workspace's sender.
func SendVerificationLink(r *web.Request, user *models.User) error {
	return auth.SendVerificationLinkWith(r, user, func(ctx context.Context, user *models.User, link string) error {
		return SenderFor(ctx).Queue(ctx, user, auth.VerificationEmail{URL: link})
	})
}
