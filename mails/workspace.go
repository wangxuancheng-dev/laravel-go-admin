package mails

import (
	"context"
	"errors"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/mail"

	"app/internal/module"
	"app/internal/tenancy"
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
// later on a queue worker: through the workspace's own server when a module
// provides one (module.WorkspaceMail) and the workspace set it up, else
// through the platform's mailer. Deciding then, rather than when the email
// was queued, follows a server saved or removed in between.
type Workspace struct{}

// critical are the emails a person needs to get back in. When the
// workspace's server fails, they go out through the platform's mailer, so a
// broken server can't lock anyone out.
var critical = []string{"auth.ResetPasswordEmail", "auth.VerificationEmail"}

func (Workspace) Send(ctx context.Context, email *mail.Email) error {
	return tenancy.BindConsole(ctx, func(ctx context.Context) error {
		own := module.WorkspaceMailer()
		if !tenancy.OnTenantDatabase(ctx) || own == nil {
			return platform(ctx, email)
		}
		handled, err := own(ctx, email)
		if !handled {
			if err != nil {
				return err
			}
			return platform(ctx, email)
		}
		if err != nil && slices.Contains(critical, email.MailableName) {
			laravel.Report(ctx, err)
			return platform(ctx, email)
		}
		return err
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
