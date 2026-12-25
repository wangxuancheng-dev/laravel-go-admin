package members

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/models"
	"app/seclog"
	"app/services"
)

// socialClient is the install's OAuth client for provider, sent back to the
// members' own callback: the staff one is behind the workspace's IP allowlist
// and signs in staff. Nil unless MEMBER_SOCIAL_LOGINS names the provider,
// since that callback URL has to be registered with it first. Workspaces' own
// SSO apps (OIDC, office chats) are for staff and are never offered here.
func socialClient(ctx context.Context, provider social.Provider) *config.OAuthClient {
	allowed := strings.Split(strings.ToLower(services.From(ctx).Env().String("MEMBER_SOCIAL_LOGINS", "")), ",")
	if !slices.ContainsFunc(allowed, func(name string) bool { return strings.TrimSpace(name) == string(provider) }) {
		return nil
	}
	cfg := config.From(ctx).Social
	var client *config.OAuthClient
	switch provider {
	case social.Google:
		client = cfg.Google
	case social.GitHub:
		client = cfg.GitHub
	case social.Microsoft:
		client = cfg.Microsoft
	}
	if client == nil || client.ClientID == "" || client.ClientSecret == "" {
		return nil
	}
	own := *client
	own.RedirectURI = "/members/auth/" + string(provider) + "/callback"
	return &own
}

// socialProviders lists the outside accounts members may sign in with.
func socialProviders(ctx context.Context) []string {
	out := []string{}
	for _, provider := range []social.Provider{social.Google, social.GitHub, social.Microsoft} {
		if socialClient(ctx, provider) != nil {
			out = append(out, string(provider))
		}
	}
	return out
}

func SocialRedirect(r *web.Request) *web.Response {
	provider := social.Provider(r.PathValue("provider"))
	client := socialClient(r, provider)
	if client == nil {
		return web.Abort(http.StatusNotFound)
	}
	return social.RedirectWith(r, provider, social.Options{Client: client})
}

func SocialCallback(r *web.Request) *web.Response {
	provider := social.Provider(r.PathValue("provider"))
	client := socialClient(r, provider)
	if client == nil {
		return web.Abort(http.StatusNotFound)
	}
	profile, err := social.UserWith(r, provider, social.Options{Client: client})
	if errors.Is(err, social.ErrDenied) {
		return web.RedirectRoute("public.members.login")
	}
	if err != nil {
		seclog.FromRequest(r, models.SecLoginFailed, nil, "", map[string]any{"reason": "social", "provider": string(provider), "via": "member"})
		return web.Fail(err)
	}

	member, err := memberForProfile(r, profile)
	if refused, ok := errors.AsType[*i18n.Error](err); ok {
		seclog.FromRequest(r, models.SecLoginFailed, nil, profile.Email, map[string]any{"reason": "social_refused", "provider": string(provider), "via": "member"})
		i18n.FlashText(r, "error", i18n.TextOf(refused))
		return web.RedirectRoute("public.members.login")
	}
	if err != nil {
		return web.Fail(err)
	}
	Login(r, member)
	seclog.FromRequest(r, models.SecLoginSuccess, nil, member.Email, map[string]any{"via": "member_" + string(provider), "member_id": member.ID})
	i18n.Flash(r, "status", "Signed in.")
	return web.RedirectRoute("public.members.account")
}

// memberForProfile is the member an outside account signs in: the one linked
// to it, else the one with its verified email (now linked), else a new one.
// An email neither side has verified never links, or whoever registered the
// address first would share the account with its owner.
func memberForProfile(ctx context.Context, profile *social.Profile) (*Member, error) {
	provider := string(profile.Provider)
	row, err := model.Query[Member]().Where("provider", "=", provider).Where("provider_id", "=", profile.ID).First(ctx)
	if err == nil {
		return activeMember(&row)
	}
	if !db.IsNotFound(err) {
		return nil, err
	}

	email := strings.ToLower(strings.TrimSpace(profile.VerifiedEmail()))
	if email == "" {
		return nil, i18n.NewError("We couldn't confirm your email address.")
	}
	row, err = model.Query[Member]().Where("email", "=", email).First(ctx)
	if err == nil {
		if _, err := activeMember(&row); err != nil {
			return nil, err
		}
		if row.Provider != nil {
			return nil, i18n.NewError("That email is already linked to a different sign-in provider.")
		}
		if !row.emailVerified() {
			return nil, i18n.NewError("Verify that email (or sign in with your password) before linking a social account.")
		}
		return &row, model.Update(ctx, &row, db.Values{"provider": provider, "provider_id": profile.ID})
	}
	if !db.IsNotFound(err) {
		return nil, err
	}

	now := date.Now(ctx)
	row = Member{
		Name: cmp.Or(profile.Name, profile.Nickname, email), Email: email, Status: StatusActive,
		EmailVerifiedAt: &now, Provider: &provider, ProviderID: &profile.ID,
	}
	err = createWithinQuota(ctx, &row)
	if errors.Is(err, errLimit) {
		return nil, i18n.NewError("This workspace has reached its plan's members limit.")
	}
	return &row, err
}

func activeMember(m *Member) (*Member, error) {
	if m.Status != StatusActive {
		return nil, i18n.NewError("This account has been disabled.")
	}
	return m, nil
}
