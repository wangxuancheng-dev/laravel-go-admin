package module

import (
	"context"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/mail"
	"go.laravel.com/web"
)

// The hooks below are how plugins (docs/plugins.md) reach the app's login,
// alerts, mail and pages. Foundation code reads them and never names a plugin.

// GroupChannel posts team alerts, such as a plan ending, to a group chat.
type GroupChannel struct {
	// Channel names the notification channel the posts go through.
	Channel string
	// Workspace loads the current workspace's group: nil when it has none.
	// Optional, for a channel that only the operators use.
	Workspace func(ctx context.Context) (route any, err error)
	// Operators reads the platform operators' group from env at boot: nil
	// when unset. Optional, for a channel only workspaces use.
	Operators func(env *config.Env) any
	// Message is the channel's post for an alert.
	Message func(title, body string) any
}

// LoginProvider is a social login each workspace can point at an app of its
// own. The app configured in env stays the platform console's: it trusts
// people no workspace chose.
type LoginProvider struct {
	// Providers are the provider names it serves, as in /auth/{provider}.
	Providers []string
	// Workspace returns the current workspace's own app for provider: nil
	// when it has none.
	Workspace func(ctx context.Context, provider string) (*WorkspaceLogin, error)
	// Refused, when set, explains a login refused for want of a trusted
	// email; an empty result keeps the default message.
	Refused func(profile *social.Profile) string
}

// WorkspaceLogin runs the OAuth flow with a workspace's own app.
type WorkspaceLogin struct {
	Redirect func(r *web.Request) *web.Response
	User     func(r *web.Request) (*social.Profile, error)
}

// WorkspaceMail sends a workspace's email through a server of its own.
// handled is false when the workspace has none (or its plan doesn't allow
// one), and the platform's mailer sends the email instead.
type WorkspaceMail func(ctx context.Context, email *mail.Email) (handled bool, err error)

// Section is a part a module adds to a console page, such as a form on
// Settings. The page renders resources/js/modules/<module>/<page>.tsx with
// the props, and leaves the section out while Props returns nil.
type Section struct {
	// Page is "settings" or "login-security".
	Page  string
	Props func(r *web.Request) (any, error)
}

// SectionProps is one section as a page receives it.
type SectionProps struct {
	Module string `json:"module"`
	Props  any    `json:"props"`
}

// Packages builds the framework packages every module installs. Each call
// builds new ones, so applications never share a package's state.
func Packages() []laravel.Package {
	var all []laravel.Package
	for _, m := range registered {
		if m.Packages != nil {
			all = append(all, m.Packages()...)
		}
	}
	return all
}

func GroupChannels() []GroupChannel {
	var all []GroupChannel
	for _, m := range registered {
		all = append(all, m.GroupChannels...)
	}
	return all
}

func LoginProviders() []LoginProvider {
	var all []LoginProvider
	for _, m := range registered {
		all = append(all, m.LoginProviders...)
	}
	return all
}

// LoginProviderFor returns the hook serving provider, or nil.
func LoginProviderFor(provider string) *LoginProvider {
	for _, m := range registered {
		for i, hook := range m.LoginProviders {
			for _, p := range hook.Providers {
				if p == provider {
					return &m.LoginProviders[i]
				}
			}
		}
	}
	return nil
}

// WorkspaceMailer returns the installed workspace mail hook, or nil.
func WorkspaceMailer() WorkspaceMail {
	for _, m := range registered {
		if m.WorkspaceMail != nil {
			return m.WorkspaceMail
		}
	}
	return nil
}

// Sections loads the sections modules add to page in scope's console, in
// module order.
func Sections(r *web.Request, scope Scope, page string) ([]SectionProps, error) {
	all := []SectionProps{}
	for _, m := range registered {
		for _, section := range m.console(scope).Sections {
			if section.Page != page {
				continue
			}
			props, err := section.Props(r)
			if err != nil {
				return nil, fmt.Errorf("module %s: %s section: %w", m.Name, page, err)
			}
			if props != nil {
				all = append(all, SectionProps{Module: m.Name, Props: props})
			}
		}
	}
	return all, nil
}

func checkHooks(m Module) {
	if m.WorkspaceMail != nil && WorkspaceMailer() != nil {
		panic(fmt.Sprintf("module: %q adds a second workspace mailer", m.Name))
	}
	for _, hook := range m.LoginProviders {
		for _, p := range hook.Providers {
			if LoginProviderFor(p) != nil {
				panic(fmt.Sprintf("module: %q serves login provider %q twice", m.Name, p))
			}
		}
	}
}
