package mails

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/lang"

	"go.laravel.com/config"
	"go.laravel.com/mail"

	"app/internal/i18n"
	"app/internal/tenancy"
	"app/modules/settings"
)

// Letter is an email the app writes itself, under the workspace's name and
// logo. It is a mailable: the mailer builds it in the recipient's language
// (models.User.PreferredLocale), or else in the sender's. Action and URL add a button; Preferences
// links the reader to where they can turn such email off.
type Letter struct {
	Subject     i18n.Text
	Lines       []i18n.Text
	Action      i18n.Text
	URL         string
	After       []i18n.Text
	Preferences bool
}

type letterView struct {
	Brand, HomeURL, LogoURL string
	Heading                 string
	Lines, After            []string
	Action, URL             string
	LinkFallback            string
	Preferences             string
	PreferencesURL          string
	Footer                  string
}

// Build renders l in ctx's language for ctx's workspace.
func (l Letter) Build(ctx context.Context) mail.Message {
	brand := Brand(ctx)
	v := letterView{
		Brand:        brand,
		HomeURL:      tenancy.ConsoleURL(ctx, "/"),
		LogoURL:      logoURL(ctx),
		Heading:      l.Subject.In(ctx),
		Lines:        render(ctx, l.Lines),
		After:        render(ctx, l.After),
		Action:       l.Action.In(ctx),
		URL:          l.URL,
		LinkFallback: lang.Get(ctx, "If the button doesn't work, paste this link into your browser:"),
		Footer:       lang.Get(ctx, "Sent by :brand.", "brand", brand),
	}
	if l.Preferences {
		v.Preferences = lang.Get(ctx, "Choose which notifications you get by email")
		v.PreferencesURL = tenancy.ConsoleURL(ctx, "/notifications/preferences")
	}
	return mail.Message{Subject: v.Heading, View: "mails.letter", Data: v}
}

// Brand is the name ctx's email goes out under: the workspace's site name, or
// the app's name on the platform and before a workspace sets one.
func Brand(ctx context.Context) string {
	if tenancy.OnTenantDatabase(ctx) {
		if name, err := settings.Get(ctx, settings.KeySiteName, ""); err == nil && strings.TrimSpace(name) != "" {
			return headerSafe(name)
		}
	}
	return config.From(ctx).App.Name
}

// logoURL is the workspace logo as an absolute URL, since mail is read away
// from the console.
func logoURL(ctx context.Context) string {
	if !tenancy.OnTenantDatabase(ctx) {
		return ""
	}
	link := settings.LogoURL(ctx)
	if strings.HasPrefix(link, "/") {
		return tenancy.ConsoleURL(ctx, link)
	}
	return link
}

func render(ctx context.Context, texts []i18n.Text) []string {
	out := make([]string, len(texts))
	for i, t := range texts {
		out[i] = t.In(ctx)
	}
	return out
}

// verifyMinutes is how long auth's verification links work.
const verifyMinutes = 60

// ResetPasswordEmail and VerificationEmail are the auth emails, in the
// recipient's saved language or else that of the request that asked for them.
// They keep URL beside the letter so a test can follow it.
type ResetPasswordEmail struct {
	URL string
	Letter
}

type VerificationEmail struct {
	URL string
	Letter
}

func ResetPassword(ctx context.Context, link string, minutes int) ResetPasswordEmail {
	return ResetPasswordEmail{URL: link, Letter: Letter{
		Subject: i18n.Key("Reset your password"),
		Lines:   []i18n.Text{i18n.Key("We received a request to reset the password for your :brand account. Use the button below to choose a new password.", "brand", Brand(ctx))},
		Action:  i18n.Key("Reset password"),
		URL:     link,
		After:   []i18n.Text{i18n.Key("This link expires in :minutes minutes. If you didn't ask to reset your password, you can ignore this email.", "minutes", strconv.Itoa(minutes))},
	}}
}

func Verification(ctx context.Context, link string, minutes int) VerificationEmail {
	return VerificationEmail{URL: link, Letter: Letter{
		Subject: i18n.Key("Verify your email address"),
		Lines:   []i18n.Text{i18n.Key("Use the button below to verify the email address for your :brand account.", "brand", Brand(ctx))},
		Action:  i18n.Key("Verify email address"),
		URL:     link,
		After:   []i18n.Text{i18n.Key("This link expires in :minutes minutes. If you didn't create an account, you can ignore this email.", "minutes", strconv.Itoa(minutes))},
	}}
}
