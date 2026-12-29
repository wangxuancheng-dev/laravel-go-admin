package members

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/cookie"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/module"
	"app/internal/tenancy"
)

const (
	sessionMemberID      = "member_auth.id"
	sessionMemberConsole = "member_auth.console"
	// sessionMemberFP holds the password hash at sign-in; a later admin (or
	// self-service) password change invalidates every other device.
	sessionMemberFP = "member_auth.fp"
	// sessionMemberIn marks a member session; the fingerprint alone can't,
	// since a member without a password has an empty one.
	sessionMemberIn = "member_auth.in"
)

type contextKey struct{}

// Current returns the signed-in visitor member, or nil.
func Current(ctx context.Context) *Member {
	m, _ := ctx.Value(contextKey{}).(*Member)
	return m
}

// rememberChange is what the response does to the browser's remember cookie:
// set token, or forget it.
type rememberChange struct {
	token  string
	forget bool
}

type rememberKey struct{}

// rememberCookie holds a Token that signs the browser back in once its session
// lapses, so an app that only wraps this site stays signed in like any other.
// It is named after the workspace: hosts sharing SESSION_DOMAIN share cookies.
func rememberCookie(r *web.Request) string {
	return "member_remember_" + strings.ReplaceAll(tenancy.Binding(r), ":", "_")
}

// remember issues the browser a token of its own, replacing the one it had.
func remember(r *web.Request, m *Member) {
	change, ok := r.Context().Value(rememberKey{}).(*rememberChange)
	if !ok {
		return
	}
	forgetToken(r)
	token, err := issueToken(r, m, "web")
	if err != nil {
		// The member is signed in all the same, until the session lapses.
		laravel.Report(r, err)
		return
	}
	*change = rememberChange{token: token}
}

// forgetToken ends the token in the browser's cookie, if any.
func forgetToken(r *web.Request) {
	if plain := r.CookieValue(rememberCookie(r)); plain != "" {
		if _, err := model.Query[Token]().Where("hash", "=", tokenHash(plain)).Delete(r); err != nil {
			laravel.Report(r, err)
		}
	}
}

// Login starts a visitor member session on this tenant host, and keeps the
// browser signed in after it lapses.
func Login(r *web.Request, m *Member) {
	startSession(r, m)
	remember(r, m)
}

func startSession(r *web.Request, m *Member) {
	r.Session().Regenerate()
	r.Session().Put(sessionMemberID, strconv.FormatInt(m.ID, 10))
	r.Session().Put(sessionMemberConsole, tenancy.Binding(r))
	r.Session().Put(sessionMemberFP, m.Password)
	r.Session().Put(sessionMemberIn, "1")
}

// Logout signs the member out of this browser without touching a staff sign-in.
func Logout(r *web.Request) {
	endSession(r)
	forgetToken(r)
	if change, ok := r.Context().Value(rememberKey{}).(*rememberChange); ok {
		*change = rememberChange{forget: true}
	}
}

func endSession(r *web.Request) {
	r.Session().Forget(sessionMemberID, sessionMemberConsole, sessionMemberFP, sessionMemberIn)
}

// LoadSession loads the member the session, or else the remember cookie, signs
// in into the request context.
type LoadSession struct{}

func (LoadSession) Handle(r *web.Request, next web.Next) *web.Response {
	change := &rememberChange{}
	r = r.WithContext(context.WithValue(r.Context(), rememberKey{}, change))
	m, err := sessionMember(r)
	if m == nil && err == nil {
		m, err = rememberedMember(r, change)
	}
	if err != nil {
		return web.Fail(err)
	}
	if m != nil {
		r = r.WithContext(context.WithValue(r.Context(), contextKey{}, m))
	}
	res := next(r)
	switch {
	case res == nil:
	case change.token != "":
		res.WithCookie(cookie.New(rememberCookie(r), change.token, memberTokenLifetime))
	case change.forget:
		res.WithoutCookie(rememberCookie(r))
	}
	return res
}

// sessionMember is the member the session signs in, nil without one; a session
// that no longer may is ended.
func sessionMember(r *web.Request) (*Member, error) {
	id, ok := r.Session().Value[string](sessionMemberID)
	if !ok || id == "" {
		return nil, nil
	}
	bound, _ := r.Session().Value[string](sessionMemberConsole)
	if bound != tenancy.Binding(r) {
		endSession(r)
		return nil, nil
	}
	row, err := model.Query[Member]().Where("status", "=", StatusActive).Find(r, id)
	if err != nil {
		if isMissing(err) {
			endSession(r)
			return nil, nil
		}
		return nil, err
	}
	fp, _ := r.Session().Value[string](sessionMemberFP)
	in, _ := r.Session().Value[string](sessionMemberIn)
	if in == "" || fp != row.Password || !row.maySignIn() {
		endSession(r)
		return nil, nil
	}
	return &row, nil
}

// rememberedMember starts a session for the member the remember cookie signs
// in, and pushes the cookie's end back as it does the token's.
func rememberedMember(r *web.Request, change *rememberChange) (*Member, error) {
	plain := r.CookieValue(rememberCookie(r))
	if plain == "" || tenancy.ScopeOf(r) != module.Tenant || !features.Enabled(r, Feature) {
		return nil, nil
	}
	m, _, err := tokenMember(r, plain)
	if err != nil {
		return nil, err
	}
	if m == nil {
		change.forget = true
		return nil, nil
	}
	startSession(r, m)
	change.token = plain
	return m, nil
}

// Authenticate sends guests to the member login page.
type Authenticate struct{}

func (Authenticate) Handle(r *web.Request, next web.Next) *web.Response {
	if Current(r) == nil {
		return web.RedirectRoute("public.members.login")
	}
	return next(r)
}

// RequireVerified sends signed-in members without a verified email to the notice page.
type RequireVerified struct{}

func (RequireVerified) Handle(r *web.Request, next web.Next) *web.Response {
	m := Current(r)
	if m == nil {
		return web.RedirectRoute("public.members.login")
	}
	if !m.verified() {
		return web.RedirectRoute("public.members.verification.notice")
	}
	return next(r)
}

// RedirectIfAuthenticated sends signed-in members to their post-login home.
type RedirectIfAuthenticated struct{}

func (RedirectIfAuthenticated) Handle(r *web.Request, next web.Next) *web.Response {
	if m := Current(r); m != nil {
		return web.RedirectRoute(memberHome(m))
	}
	return next(r)
}

func memberHome(m *Member) string {
	if m.verified() {
		return "public.members.account"
	}
	return "public.members.verification.notice"
}

// RequireMember is for handlers that must have a member without redirecting
// (JSON clients). Prefer Authenticate on web routes.
func RequireMember(r *web.Request) (*Member, *web.Response) {
	m := Current(r)
	if m == nil {
		return nil, web.Abort(http.StatusUnauthorized)
	}
	return m, nil
}
