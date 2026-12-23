package mails

import (
	"context"
	"errors"
	"fmt"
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

// PlatformConsoleMailer is the mailer for the platform console and for
// workspace fall-backs; bootstrap registers Platform under it.
const PlatformConsoleMailer = "platform"

// Mailer returns the mailer for email sent from ctx: Workspace inside a
// workspace, else the platform console mailer (Settings SMTP, then MAIL_MAILER).
func Mailer(ctx context.Context) *mail.Mailer {
	if tenancy.OnTenantDatabase(ctx) {
		return mail.Use(WorkspaceMailer)
	}
	return mail.Use(PlatformConsoleMailer)
}

// Workspace sends a workspace's email when it's delivered, in the request or
// later on a queue worker: through the workspace's own server when a module
// provides one (module.WorkspaceMail) and the workspace set it up, else
// through the platform's mailer. Deciding then, rather than when the email
// was queued, follows a server saved or removed in between.
type Workspace struct{}

// critical are the emails a person needs to get back in. When the
// workspace's server fails, they go out through the platform's mailer, so a
// broken server can't lock anyone out. An email is named by its mailable's
// type.
var critical = []string{fmt.Sprintf("%T", ResetPasswordEmail{}), fmt.Sprintf("%T", VerificationEmail{})}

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

// Platform sends platform-console email (and workspace fall-backs): through
// SMTP accounts saved under platform Settings when present, else MAIL_MAILER
// (env SMTP_* when that mailer is smtp).
type Platform struct{}

func (Platform) Send(ctx context.Context, email *mail.Email) error {
	return platform(ctx, email)
}

var (
	errWorkspaceDefault = errors.New("mails: MAIL_MAILER can't be workspace: it names the platform's own mailer")
	errPlatformDefault  = errors.New("mails: MAIL_MAILER can't be platform: it names the platform console mailer")
)

func platform(ctx context.Context, email *mail.Email) error {
	if own := module.PlatformMailer(); own != nil {
		handled, err := own(ctx, email)
		if handled {
			return err
		}
		if err != nil {
			return err
		}
	}
	name := config.From(ctx).Mail.Mailer
	if name == WorkspaceMailer {
		return errWorkspaceDefault
	}
	if name == PlatformConsoleMailer {
		return errPlatformDefault
	}
	return mail.Use(name).SendEmail(ctx, email)
}
