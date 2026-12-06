package sociallogin

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strings"

	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/loginflow"
	"app/handlers/registrations"
	"app/internal/features"
	"app/internal/softdelete"
	"app/models"
	"app/seclog"
	"app/services"
)

func Redirect(r *web.Request) *web.Response {
	if !features.Enabled(r, features.SSO) {
		return web.Abort(404)
	}
	return social.Redirect(r, social.Provider(r.PathValue("provider")))
}

func Callback(r *web.Request) *web.Response {
	if !features.Enabled(r, features.SSO) {
		return web.Abort(404)
	}
	provider := social.Provider(r.PathValue("provider"))
	profile, err := social.User(r, provider)
	if errors.Is(err, social.ErrDenied) {
		return web.RedirectRoute("login")
	}
	if errors.Is(err, social.ErrNotConfigured) {
		return web.Abort(404)
	}
	if err != nil {
		seclog.FromRequest(r, models.SecLoginFailed, nil, "", map[string]any{"reason": "social", "provider": string(provider)})
		return web.Fail(err)
	}

	user, err := findOrCreateUser(r, profile)
	if errors.Is(err, errSignUpClosed) {
		inertia.Flash(r, "error", "No account matches that sign-in, and registration is closed.")
		return web.RedirectRoute("login")
	}
	if errors.Is(err, errUnverifiedLocal) {
		inertia.Flash(r, "error", "Verify that email (or sign in with your password) before linking a social account.")
		return web.RedirectRoute("login")
	}
	if errors.Is(err, actions.ErrUserLimit) {
		inertia.Flash(r, "error", "This workspace has reached its plan's user limit.")
		return web.RedirectRoute("login")
	}
	if errors.Is(err, errProviderConflict) {
		inertia.Flash(r, "error", "That email is already linked to a different sign-in provider.")
		return web.RedirectRoute("login")
	}
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		inertia.Flash(r, "error", "We couldn't confirm your email address.")
		return web.RedirectRoute("login")
	}
	return loginflow.AfterCredential(r, user, true, string(provider))
}

var (
	// errSignUpClosed refuses to create an account when sign-up is closed (or
	// needs an invite, which a social login can't carry).
	errSignUpClosed = errors.New("sign-up is closed")
	// errUnverifiedLocal refuses to attach OAuth to a password account that
	// never verified its email — otherwise an attacker who registered first
	// could be taken over by whoever controls that inbox at the IdP.
	errUnverifiedLocal = errors.New("local account email is unverified")
	// errProviderConflict refuses to rebind an account that already uses
	// another social provider.
	errProviderConflict = errors.New("email linked to another provider")
)

func findOrCreateUser(ctx context.Context, profile *social.Profile) (*models.User, error) {
	linked, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).
		Where("provider", "=", string(profile.Provider)).
		Where("provider_id", "=", profile.ID).
		First(ctx)
	if err == nil {
		return &linked, nil
	}
	if !db.IsNotFound(err) {
		return nil, err
	}

	email := strings.ToLower(strings.TrimSpace(profile.VerifiedEmail()))
	if email == "" {
		return nil, nil
	}

	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Where("email", "=", email).First(ctx)
	if db.IsNotFound(err) {
		if !registrations.Open(ctx) || registrations.InviteRequired(ctx) {
			return nil, errSignUpClosed
		}
		if err := actions.CheckUserLimit(ctx); err != nil {
			return nil, err
		}
		now := date.Now(ctx)
		secret, err := randomSecret()
		if err != nil {
			return nil, err
		}
		hashed, err := hash.Make(ctx, secret)
		if err != nil {
			return nil, err
		}
		provider := string(profile.Provider)
		providerID := profile.ID
		user = models.User{
			Name:            cmp.Or(profile.Name, email),
			Email:           email,
			Password:        hashed,
			EmailVerifiedAt: &now,
			Provider:        &provider,
			ProviderID:      &providerID,
		}
		if err := model.Create(ctx, &user); err != nil {
			return nil, err
		}
		return &user, nil
	}
	if err != nil {
		return nil, err
	}

	if user.Provider != nil && *user.Provider != string(profile.Provider) {
		return nil, errProviderConflict
	}
	if user.EmailVerifiedAt == nil {
		return nil, errUnverifiedLocal
	}
	if user.Provider == nil {
		if err := model.Update(ctx, &user, db.Values{
			"provider":    string(profile.Provider),
			"provider_id": profile.ID,
		}); err != nil {
			return nil, err
		}
	}
	return &user, nil
}

func randomSecret() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// Providers lists the sign-in providers the login page offers: none for a
// tenant whose plan lacks single sign-on.
func Providers(ctx context.Context) []string {
	if !features.Enabled(ctx, features.SSO) {
		return nil
	}
	return Configured(ctx)
}

// Configured lists the social/OIDC providers with credentials, built in or
// added by an installed plugin.
func Configured(ctx context.Context) []string {
	return append(fromEnv(), services.From(ctx).SocialLogins()...)
}

func fromEnv() []string {
	var out []string
	if os.Getenv("GOOGLE_CLIENT_ID") != "" && os.Getenv("GOOGLE_CLIENT_SECRET") != "" {
		out = append(out, "google")
	}
	if os.Getenv("GITHUB_CLIENT_ID") != "" && os.Getenv("GITHUB_CLIENT_SECRET") != "" {
		out = append(out, "github")
	}
	if os.Getenv("MICROSOFT_CLIENT_ID") != "" && os.Getenv("MICROSOFT_CLIENT_SECRET") != "" {
		out = append(out, "microsoft")
	}
	if oidcConfigured() {
		out = append(out, oidcName())
	}
	return out
}

func oidcName() string {
	name := strings.TrimSpace(os.Getenv("OIDC_NAME"))
	if name == "" {
		return "oidc"
	}
	return strings.ToLower(name)
}

func oidcConfigured() bool {
	return os.Getenv("OIDC_CLIENT_ID") != "" &&
		os.Getenv("OIDC_CLIENT_SECRET") != "" &&
		os.Getenv("OIDC_AUTHORIZE_URL") != "" &&
		os.Getenv("OIDC_TOKEN_URL") != "" &&
		os.Getenv("OIDC_USERINFO_URL") != ""
}

// OIDCProviderFrom builds a custom OIDC OAuth2 driver from Laravel's config Env
// (process + .env / test overlays). Prefer this at boot over os.Getenv alone.
func OIDCProviderFrom(env *config.Env) (social.Provider, social.OAuth2, bool) {
	if env == nil {
		return "", social.OAuth2{}, false
	}
	id := env.String("OIDC_CLIENT_ID", "")
	secret := env.String("OIDC_CLIENT_SECRET", "")
	authorize := env.String("OIDC_AUTHORIZE_URL", "")
	token := env.String("OIDC_TOKEN_URL", "")
	userinfo := env.String("OIDC_USERINFO_URL", "")
	if id == "" || secret == "" || authorize == "" || token == "" || userinfo == "" {
		return "", social.OAuth2{}, false
	}
	name := strings.ToLower(strings.TrimSpace(env.String("OIDC_NAME", "oidc")))
	if name == "" {
		name = "oidc"
	}
	scopes := []string{"openid", "profile", "email"}
	if raw := env.String("OIDC_SCOPES", ""); raw != "" {
		scopes = strings.Fields(raw)
	}
	return social.Provider(name), social.OAuth2{
		AuthorizeURL: authorize,
		TokenURL:     token,
		Scopes:       scopes,
		ClientID:     id,
		ClientSecret: secret,
		RedirectURI:  env.String("OIDC_REDIRECT_URI", ""),
		User:         social.UserInfo(userinfo),
	}, true
}
