package members

import (
	"context"
	"net/http"
	"strconv"

	"go.laravel.com/model"
	"go.laravel.com/web"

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

// Login starts a visitor member session on this tenant host.
func Login(r *web.Request, m *Member) {
	r.Session().Regenerate()
	r.Session().Put(sessionMemberID, strconv.FormatInt(m.ID, 10))
	r.Session().Put(sessionMemberConsole, tenancy.Binding(r))
	r.Session().Put(sessionMemberFP, m.Password)
	r.Session().Put(sessionMemberIn, "1")
}

// Logout ends the visitor member session without touching a staff sign-in.
func Logout(r *web.Request) {
	r.Session().Forget(sessionMemberID, sessionMemberConsole, sessionMemberFP, sessionMemberIn)
}

// LoadSession loads an active member from the session into the request context.
type LoadSession struct{}

func (LoadSession) Handle(r *web.Request, next web.Next) *web.Response {
	id, ok := r.Session().Value[string](sessionMemberID)
	if !ok || id == "" {
		return next(r)
	}
	bound, _ := r.Session().Value[string](sessionMemberConsole)
	if bound != tenancy.Binding(r) {
		Logout(r)
		return next(r)
	}
	row, err := model.Query[Member]().Where("status", "=", StatusActive).Find(r, id)
	if err != nil {
		if isMissing(err) {
			Logout(r)
			return next(r)
		}
		return web.Fail(err)
	}
	fp, _ := r.Session().Value[string](sessionMemberFP)
	in, _ := r.Session().Value[string](sessionMemberIn)
	if in == "" || fp != row.Password || !row.maySignIn() {
		Logout(r)
		return next(r)
	}
	return next(r.WithContext(context.WithValue(r.Context(), contextKey{}, &row)))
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
