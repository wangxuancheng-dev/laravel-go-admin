package mails

import (
	"context"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/mail"

	"app/internal/i18n"
	"app/internal/tenancy"
	"app/modules/settings"
)

// Letter is an email the app writes itself, in the reader's language, under
// the workspace's name and logo. Action and URL add a button; Preferences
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

// In renders l in loc for ctx's workspace.
func (l Letter) In(ctx context.Context, loc i18n.Locale) mail.Message {
	brand := Brand(ctx)
	v := letterView{
		Brand:        brand,
		HomeURL:      tenancy.ConsoleURL(ctx, "/"),
		LogoURL:      logoURL(ctx),
		Heading:      l.Subject.In(loc),
		Lines:        render(l.Lines, loc),
		After:        render(l.After, loc),
		Action:       l.Action.In(loc),
		URL:          l.URL,
		LinkFallback: i18n.Key("mail.link_fallback").In(loc),
		Footer:       i18n.Key("mail.footer", "brand", brand).In(loc),
	}
	if l.Preferences {
		v.Preferences = i18n.Key("mail.preferences").In(loc)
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

func render(texts []i18n.Text, loc i18n.Locale) []string {
	out := make([]string, len(texts))
	for i, t := range texts {
		out[i] = t.In(loc)
	}
	return out
}

// verifyMinutes is how long auth's verification links work.
const verifyMinutes = 60

// ResetPasswordEmail and VerificationEmail are the auth emails, rendered in
// the language of the request that asked for them (the reader is on the page
// right now). They keep URL beside the message so a test can follow it.
type ResetPasswordEmail struct {
	URL string
	mail.Message
}

type VerificationEmail struct {
	URL string
	mail.Message
}

func ResetPassword(ctx context.Context, link string, minutes int) ResetPasswordEmail {
	return ResetPasswordEmail{URL: link, Message: Letter{
		Subject: i18n.Key("mail.reset.subject"),
		Lines:   []i18n.Text{i18n.Key("mail.reset.intro", "brand", Brand(ctx))},
		Action:  i18n.Key("mail.reset.action"),
		URL:     link,
		After:   []i18n.Text{i18n.Key("mail.reset.outro", "minutes", strconv.Itoa(minutes))},
	}.In(ctx, i18n.LocaleOf(ctx))}
}

func Verification(ctx context.Context, link string, minutes int) VerificationEmail {
	return VerificationEmail{URL: link, Message: Letter{
		Subject: i18n.Key("mail.verify.subject"),
		Lines:   []i18n.Text{i18n.Key("mail.verify.intro", "brand", Brand(ctx))},
		Action:  i18n.Key("mail.verify.action"),
		URL:     link,
		After:   []i18n.Text{i18n.Key("mail.verify.outro", "minutes", strconv.Itoa(minutes))},
	}.In(ctx, i18n.LocaleOf(ctx))}
}
