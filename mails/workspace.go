package mails

import (
	"context"
	"errors"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/mail"

	"app/internal/features"
	"app/internal/tenancy"
	"app/modules/settings"
)

// WorkspaceMailer is the name of the mailer that workspace email goes
// through; bootstrap registers Workspace under it.
const WorkspaceMailer = "workspace"

// Mailer returns the mailer for email sent from ctx: Workspace inside a
// workspace, else the platform's (MAIL_MAILER).
func Mailer(ctx context.Context) *mail.Mailer {
	if tenancy.OnTenantDatabase(ctx) {
		return mail.Use(WorkspaceMailer)
	}
	return mail.Use(config.From(ctx).Mail.Mailer)
}

// Workspace sends a workspace's email when it's delivered, in the request or
// later on a queue worker: through the workspace's own server while its plan
// includes custom mail, else through the platform's mailer. Deciding then,
// rather than when the email was queued, follows a server saved or removed
// in between.
type Workspace struct{}

// critical are the emails a person needs to get back in. When the
// workspace's server fails, they go out through the platform's mailer, so a
// broken server can't lock anyone out.
var critical = []string{"auth.ResetPasswordEmail", "auth.VerificationEmail"}

func (Workspace) Send(ctx context.Context, email *mail.Email) error {
	return tenancy.BindConsole(ctx, func(ctx context.Context) error {
		if !tenancy.OnTenantDatabase(ctx) {
			return platform(ctx, email)
		}
		server, ok, err := settings.LoadMailServer(ctx)
		if err != nil {
			return err
		}
		if !ok || !features.Enabled(ctx, features.CustomMail) {
			return platform(ctx, email)
		}

		own := *email
		own.From = server.From(email.From.Name)
		sendErr := server.Transport(ctx).Send(ctx, &own)
		if err := settings.RecordMailError(ctx, sendErr); err != nil {
			laravel.Report(ctx, err)
		}
		if sendErr != nil && slices.Contains(critical, email.MailableName) {
			laravel.Report(ctx, sendErr)
			return platform(ctx, email)
		}
		return sendErr
	})
}

var errWorkspaceDefault = errors.New("mails: MAIL_MAILER can't be workspace: it names the platform's own mailer")

func platform(ctx context.Context, email *mail.Email) error {
	name := config.From(ctx).Mail.Mailer
	if name == WorkspaceMailer {
		return errWorkspaceDefault
	}
	return mail.Use(name).SendEmail(ctx, email)
}
