package members

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/captcha"
	"app/internal/i18n"
	"app/internal/loginsec"
	"app/internal/module"
	"app/models"
	"app/seclog"
	"app/services"
)

const purposePhoneLogin = "member-login"

// phoneTexter is the SMS hook when this workspace can text codes, else nil.
func phoneTexter(ctx context.Context) *module.PhoneCodes {
	texter := module.PhoneTexter()
	if texter == nil || !texter.Ready(ctx) {
		return nil
	}
	return texter
}

func phoneLoginEnabled(ctx context.Context) bool {
	return phoneTexter(ctx) != nil
}

type phoneCodeForm struct {
	Phone        string `json:"phone"`
	Website      string `json:"website"`
	CaptchaToken string `json:"captcha_token"`
}

func (f *phoneCodeForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Phone, rule.Required.Message("Phone number is required."), rule.Max(32)),
		rule.Field(&f.Website, rule.Max(0).Message("This field must be empty.")),
		rule.Field(&f.CaptchaToken, rule.Max(2048).Message("Captcha token is too long.")),
	)
}

// normalizedPhone returns the number in E.164 form, or the form error.
func normalizedPhone(r *web.Request, texter *module.PhoneCodes, raw string) (string, *web.Response) {
	phone, err := texter.Normalize(r, raw)
	if err != nil {
		return "", web.Invalid("phone", err.Error())
	}
	return phone, nil
}

// PhoneCodeStore texts a sign-in code. Any number gets one: signing in with
// a new number creates the account, so there is nothing to keep secret.
func PhoneCodeStore(r *web.Request) *web.Response {
	texter := phoneTexter(r)
	if texter == nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[phoneCodeForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Website != "" {
		return web.Back()
	}
	if err := captcha.Verify(r, services.From(r).Captcha(), form.CaptchaToken, r.IP()); err != nil {
		return i18n.InvalidText(r, "captcha_token", i18n.TextOf(err))
	}
	phone, res := sendLoginCode(r, texter, form.Phone)
	if res != nil {
		return res
	}
	i18n.Flash(r, "status", "We texted a code to :phone.", "phone", phone)
	return web.Back()
}

func sendLoginCode(r *web.Request, texter *module.PhoneCodes, raw string) (string, *web.Response) {
	phone, res := normalizedPhone(r, texter, raw)
	if res != nil {
		return "", res
	}
	return phone, texter.Send(r, purposePhoneLogin, phone)
}

type phoneLoginForm struct {
	Phone string `json:"phone"`
	Code  string `json:"code"`
}

func (f *phoneLoginForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Phone, rule.Required.Message("Phone number is required."), rule.Max(32)),
		rule.Field(&f.Code, rule.Required.Message("Enter the code we texted you."), rule.Max(12)),
	)
}

// PhoneLoginStore signs in the member who holds the number once the texted
// code is entered, creating one for a number seen for the first time.
func PhoneLoginStore(r *web.Request) *web.Response {
	texter := phoneTexter(r)
	if texter == nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[phoneLoginForm]()
	if err != nil {
		return web.Fail(err)
	}
	member, res := phoneLogin(r, texter, form.Phone, form.Code)
	if res != nil {
		return res
	}
	Login(r, member)
	i18n.Flash(r, "status", "Signed in.")
	return web.RedirectRoute("public.members.account")
}

// phoneLogin spends a texted code and returns the member it signs in, for
// the web form and the app API alike.
func phoneLogin(r *web.Request, texter *module.PhoneCodes, raw, code string) (*Member, *web.Response) {
	phone, res := normalizedPhone(r, texter, raw)
	if res != nil {
		return nil, res
	}
	throttle := loginsec.Throttle{Prefix: "member-phone-login", Email: phone, IP: r.IPNetwork()}
	if err := throttle.Check(r); err != nil {
		if over, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return nil, web.Fail(over.On("code", "Too many login attempts. Please try again later."))
		}
		return nil, web.Fail(err)
	}
	ok, err := texter.Check(r, purposePhoneLogin, phone, code)
	if err != nil {
		return nil, web.Fail(err)
	}
	if !ok {
		throttle.Failed(r)
		seclog.FromRequest(r, models.SecLoginFailed, nil, phone, map[string]any{"reason": "sms_code", "via": "member"})
		return nil, i18n.Invalid(r, "code", "The code is invalid or has expired.")
	}
	throttle.Succeeded(r)

	member, err := memberForPhone(r, phone)
	if errors.Is(err, errLimit) {
		return nil, i18n.Invalid(r, "phone", "This workspace has reached its plan's members limit.")
	}
	if err != nil {
		return nil, web.Fail(err)
	}
	if member.Status != StatusActive {
		seclog.FromRequest(r, models.SecLoginFailed, nil, phone, map[string]any{"reason": "disabled", "via": "member"})
		return nil, i18n.Invalid(r, "phone", "This account has been disabled.")
	}
	seclog.FromRequest(r, models.SecLoginSuccess, nil, phone, map[string]any{"via": "member_sms", "member_id": member.ID})
	return member, nil
}

// memberForPhone is the member a texted code proved phone for: the one who
// verified it, else the oldest member with it on file (now verified), else
// a new member named after the number.
func memberForPhone(ctx context.Context, phone string) (*Member, error) {
	row, err := model.Query[Member]().Where("phone", "=", phone).WhereNotNull("phone_verified_at").First(ctx)
	if err == nil {
		return &row, nil
	}
	if !db.IsNotFound(err) {
		return nil, err
	}
	now := date.Now(ctx)
	row, err = model.Query[Member]().Where("phone", "=", phone).OrderBy("id").First(ctx)
	if err == nil {
		if err := model.Update(ctx, &row, db.Values{"phone_verified_at": now}); err != nil {
			return nil, err
		}
		row.PhoneVerifiedAt = &now
		return &row, nil
	}
	if !db.IsNotFound(err) {
		return nil, err
	}
	row = Member{Name: maskedPhone(phone), Phone: phone, Status: StatusActive, PhoneVerifiedAt: &now}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		if err := assertMemberQuota(ctx); err != nil {
			return err
		}
		return model.Create(ctx, &row)
	})
	return &row, err
}

// maskedPhone stands in for the name of a member who signed up by phone:
// the last four digits, which they can change on their account page.
func maskedPhone(phone string) string {
	if len(phone) <= 4 {
		return phone
	}
	return "****" + phone[len(phone)-4:]
}

func bindPurpose(memberID int64) string {
	return "member-bind:" + strconv.FormatInt(memberID, 10)
}

type phoneBindCodeForm struct {
	Phone string `json:"phone"`
}

func (f *phoneBindCodeForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Phone, rule.Required.Message("Phone number is required."), rule.Max(32)))
}

// AccountPhoneCodeStore texts a code to the number a member wants on their
// account.
func AccountPhoneCodeStore(r *web.Request) *web.Response {
	texter := phoneTexter(r)
	if texter == nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[phoneBindCodeForm]()
	if err != nil {
		return web.Fail(err)
	}
	phone, res := normalizedPhone(r, texter, form.Phone)
	if res != nil {
		return res
	}
	m := Current(r)
	if res := phoneTaken(r, m.ID, phone); res != nil {
		return res
	}
	if res := texter.Send(r, bindPurpose(m.ID), phone); res != nil {
		return res
	}
	i18n.Flash(r, "status", "We texted a code to :phone.", "phone", phone)
	return web.Back()
}

// AccountPhoneUpdate puts the number on the account once its code is
// entered; it then signs the member in.
func AccountPhoneUpdate(r *web.Request) *web.Response {
	texter := phoneTexter(r)
	if texter == nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[phoneLoginForm]()
	if err != nil {
		return web.Fail(err)
	}
	phone, res := normalizedPhone(r, texter, form.Phone)
	if res != nil {
		return res
	}
	m := Current(r)
	key := "member-phone-bind:" + strconv.FormatInt(m.ID, 10)
	throttle := loginsec.Throttle{Prefix: key, Email: phone, IP: r.IPNetwork()}
	if err := throttle.Check(r); err != nil {
		if over, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(over.On("code", "Too many attempts. Please try again later."))
		}
		return web.Fail(err)
	}
	ok, err := texter.Check(r, bindPurpose(m.ID), phone, form.Code)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		throttle.Failed(r)
		return i18n.Invalid(r, "code", "The code is invalid or has expired.")
	}
	throttle.Succeeded(r)
	if res := phoneTaken(r, m.ID, phone); res != nil {
		return res
	}
	now := date.Now(r)
	if err := model.Update(r, m, db.Values{"phone": phone, "phone_verified_at": now}); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Your phone number is now :phone.", "phone", phone)
	return web.RedirectRoute("public.members.account")
}

// phoneTaken refuses a number another member already signs in with.
func phoneTaken(r *web.Request, memberID int64, phone string) *web.Response {
	taken, err := model.Query[Member]().Where("phone", "=", phone).WhereNotNull("phone_verified_at").
		Where("id", "<>", memberID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if taken {
		return i18n.Invalid(r, "phone", "That phone number is already in use.")
	}
	return nil
}
