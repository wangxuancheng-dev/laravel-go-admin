package members

import (
	"errors"
	"strings"

	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/internal/tenancy"
)

// Caps how many member auth emails one IP may trigger per day across
// register, forgot-password, and verification resend — so rotating addresses
// can't burn the workspace mail quota cheaply.
const memberAuthMailPerIPDay = 20

func throttleMemberAuthMail(r *web.Request) *web.Response {
	key := tenancy.Key(r, "member-auth-mail:"+r.IPNetwork())
	if _, err := rate.Attempt(r, key, rate.PerDay(memberAuthMailPerIPDay)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many email requests from this network. Please try again tomorrow."))
		}
		return web.Fail(err)
	}
	return nil
}

func throttleMemberRegister(r *web.Request, email string) *web.Response {
	if res := throttleMemberAuthMail(r); res != nil {
		return res
	}
	limit := rate.PerMinute(5)
	key := tenancy.Key(r, "member-register:"+strings.ToLower(email)+"|"+r.IPNetwork())
	if _, err := rate.Attempt(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many registration attempts. Please try again later."))
		}
		return web.Fail(err)
	}
	return nil
}

func throttleMemberReset(r *web.Request, email string) *web.Response {
	if res := throttleMemberAuthMail(r); res != nil {
		return res
	}
	limit := rate.PerMinute(5)
	key := tenancy.Key(r, "member-password-reset:"+strings.ToLower(email)+"|"+r.IPNetwork())
	if _, err := rate.Attempt(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many reset attempts. Please try again later."))
		}
		return web.Fail(err)
	}
	return nil
}

func throttleMemberVerifyResend(r *web.Request, email string) *web.Response {
	if res := throttleMemberAuthMail(r); res != nil {
		return res
	}
	limit := rate.PerMinute(3)
	key := tenancy.Key(r, "member-verify-resend:"+strings.ToLower(email)+"|"+r.IPNetwork())
	if _, err := rate.Attempt(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many resend attempts. Please try again later."))
		}
		return web.Fail(err)
	}
	return nil
}
