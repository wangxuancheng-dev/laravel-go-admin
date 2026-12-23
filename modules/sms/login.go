package sms

import (
	"errors"
	"net/http"

	"go.laravel.com/lang"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/loginflow"
	"app/internal/captcha"
	"app/internal/i18n"
	"app/internal/loginsec"
	"app/internal/module"
	"app/internal/pwned"
	"app/internal/tenancy"
	"app/models"
	"app/seclog"
	"app/services"
)

// CodeForm asks for a code to be texted. The captcha stands in front of it as
// it does on the password form: every text costs money.
type CodeForm struct {
	Phone        string `json:"phone"`
	CaptchaToken string `json:"captcha_token"`
}

func (f *CodeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Phone, rule.Required, rule.Max(30), rule.Func(validPhone)),
		rule.Field(&f.CaptchaToken, rule.Max(2048)),
	)
}

// storeCode is the request for a code by a signed-out visitor, for signing
// in or resetting a password. It answers the same whether or not the number
// belongs to an account.
func storeCode(r *web.Request, purpose string, enabled func() bool) *web.Response {
	if !enabled() {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[CodeForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := captcha.Verify(r, services.From(r).Captcha(), form.CaptchaToken, r.IP()); err != nil {
		return web.Invalid("captcha_token", err.Error())
	}
	phone := normalized(r, form.Phone)
	if res := throttleSend(r, phone); res != nil {
		return res
	}

	user, err := userByPhone(r, phone)
	if err != nil {
		return web.Fail(err)
	}
	if user != nil && !user.IsDisabled() {
		if res := textCode(r, purpose, phone, phone); res != nil {
			return res
		}
	}
	i18n.Flash(r, "status", "If that number is registered, we've texted it a code.")

	return web.Back()
}

func StoreLoginCode(r *web.Request) *web.Response {
	return storeCode(r, purposeLogin, func() bool { return loginEnabled(r) })
}

func StoreResetCode(r *web.Request) *web.Response {
	return storeCode(r, purposeReset, func() bool { return resetEnabled(r) })
}

type LoginForm struct {
	Phone    string `json:"phone"`
	Code     string `json:"code"`
	Remember bool   `json:"remember"`
}

func (f *LoginForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Phone, rule.Required, rule.Max(30), rule.Func(validPhone)),
		rule.Field(&f.Code, rule.Required, rule.Max(12)),
	)
}

// StoreLogin signs in the account that holds the number, once the code
// texted to it is entered. It then runs the same steps as the password form:
// a disabled account is refused and a TOTP challenge still follows.
func StoreLogin(r *web.Request) *web.Response {
	if !loginEnabled(r) {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[LoginForm]()
	if err != nil {
		return web.Fail(err)
	}
	phone := normalized(r, form.Phone)

	limit := loginsec.LoginLimit(r)
	key := tenancy.Key(r, "sms-login:"+phone+"|"+r.IPNetwork())
	if _, err := rate.Check(r, key, limit); err != nil {
		if over, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(over.On("code", lang.Get(r, "Too many login attempts. Please try again later.")))
		}
		return web.Fail(err)
	}

	user, err := verified(r, purposeLogin, phone, phone, form.Code)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		_ = rate.Hit(r, key, limit)
		seclog.FromRequest(r, models.SecLoginFailed, nil, phone, map[string]any{"reason": "sms_code", "via": "sms"})
		return i18n.Invalid(r, "code", "The code is invalid or has expired.")
	}
	_ = rate.Clear(r, key)

	return loginflow.AfterCredential(r, user, form.Remember, "sms")
}

// verified returns the account that holds phone when code is the one texted
// for purpose, spending it; nil for a wrong code or an unknown number.
func verified(r *web.Request, purpose, subject, phone, code string) (*models.User, error) {
	user, err := userByPhone(r, phone)
	if err != nil || user == nil {
		return nil, err
	}
	ok, err := codesFor(r, purpose, subject).Verify(r, code)
	if err != nil || !ok {
		return nil, err
	}

	return user, nil
}

type ResetForm struct {
	Phone                string `json:"phone"`
	Code                 string `json:"code"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
}

func (f *ResetForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Phone, rule.Required, rule.Max(30), rule.Func(validPhone)),
		rule.Field(&f.Code, rule.Required, rule.Max(12)),
		rule.Field(&f.Password, rule.Required, rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password, rule.Confirmed),
	)
}

// UpdateReset sets a new password for the account that holds the number, and
// signs it out everywhere else. The code is only spent once the new password
// passed validation.
func UpdateReset(r *web.Request) *web.Response {
	if !resetEnabled(r) {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[ResetForm]()
	if err != nil {
		return web.Fail(err)
	}
	phone := normalized(r, form.Phone)
	if res := throttleCheck(r, phone); res != nil {
		return res
	}

	user, err := verified(r, purposeReset, phone, phone, form.Code)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return i18n.Invalid(r, "code", "The code is invalid or has expired.")
	}

	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, user, db.Values{"password": hashed}); err != nil {
		return web.Fail(err)
	}
	if err := actions.SignOutEverywhere(r, user); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Your password has been reset.")

	return web.RedirectRoute("login")
}

// captchaProps are the page props the captcha widget reads, for a section
// that asks for a code.
func captchaProps(r *web.Request) map[string]any {
	return captcha.PageProps(r, services.From(r).Captcha())
}

// loginSection offers the code form under the password form.
var loginSection = module.Section{
	Page: "login",
	Props: func(r *web.Request) (any, error) {
		if !loginEnabled(r) {
			return nil, nil
		}
		return map[string]any{"captcha": captchaProps(r)}, nil
	},
}

var resetSection = module.Section{
	Page: "forgot-password",
	Props: func(r *web.Request) (any, error) {
		if !resetEnabled(r) {
			return nil, nil
		}
		return map[string]any{"captcha": captchaProps(r)}, nil
	},
}
