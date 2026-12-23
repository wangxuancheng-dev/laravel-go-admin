package webauthn

import (
	"errors"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/handlers/loginflow"
	"app/internal/i18n"
	"app/internal/passkeys"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
	"app/seclog"
)

type registerOptionsForm struct {
	CurrentPassword string `json:"current_password"`
	Code            string `json:"code"`
}

func (f *registerOptionsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CurrentPassword, rule.Required, rule.Max(255)),
		rule.Field(&f.Code, rule.Max(64)),
	)
}

func RegisterOptions(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	form, err := r.Validate[registerOptionsForm]()
	if err != nil {
		return web.Fail(err)
	}
	if !hash.Check(form.CurrentPassword, user.Password) {
		return i18n.Invalid(r, "current_password", "The current password is incorrect.")
	}
	if user.HasTwoFactor() {
		if form.Code == "" {
			return i18n.Invalid(r, "code", "Enter your authentication code.")
		}
		ok, err := actions.VerifyTwoFactor(r, user, form.Code)
		if tooMany, limited := errors.AsType[*rate.TooManyAttemptsError](err); limited {
			return web.Fail(tooMany.On("code", "Too many attempts. Please try again later."))
		}
		if err != nil {
			return web.Fail(err)
		}
		if !ok {
			return i18n.Invalid(r, "code", "The authentication code is invalid.")
		}
	}
	wa, err := passkeys.New(r)
	if err != nil {
		return web.Fail(err)
	}
	wu, err := passkeys.LoadUser(r, *user)
	if err != nil {
		return web.Fail(err)
	}
	options, session, err := wa.BeginRegistration(wu,
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired))
	if err != nil {
		return web.Fail(err)
	}
	if err := passkeys.PutSession(r, passkeys.SessionRegisterKey(), session); err != nil {
		return web.Fail(err)
	}
	return web.JSON(options)
}

func RegisterFinish(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	session, err := passkeys.TakeSession(r, passkeys.SessionRegisterKey())
	if err != nil {
		return web.Fail(err)
	}
	wa, err := passkeys.New(r)
	if err != nil {
		return web.Fail(err)
	}
	wu, err := passkeys.LoadUser(r, *user)
	if err != nil {
		return web.Fail(err)
	}
	cred, err := wa.FinishRegistration(wu, *session, r.Request)
	if err != nil {
		seclog.FromRequest(r, models.SecPasskeyFailed, &user.ID, user.Email, map[string]any{"phase": "register"})
		return web.Fail(err)
	}
	name := r.URL.Query().Get("name")
	if err := passkeys.SaveCredential(r, user.ID, name, cred); err != nil {
		return web.Fail(err)
	}
	seclog.FromRequest(r, models.SecPasskeyRegister, &user.ID, user.Email, nil)
	i18n.Flash(r, "status", "Passkey registered.")
	if r.ExpectsJSON() {
		return web.Created(map[string]string{"status": "ok"})
	}
	return web.Redirect(tenancy.Path(r, "/profile"))
}

func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	cred, err := model.FromRoute[models.WebAuthnCredential](r, "credential")
	if err != nil {
		return web.Fail(err)
	}
	if cred.UserID != user.ID {
		return web.Abort(403)
	}
	if err := model.Delete(r, &cred); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Passkey removed.")
	return web.Redirect(tenancy.Path(r, "/profile"))
}

type loginStart struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *loginStart) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Email, rule.Required, rule.Email))
}

func LoginOptions(r *web.Request) *web.Response {
	form, err := r.Validate[loginStart]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := rate.Attempt(r, tenancy.Key(r, "passkey-options:"+r.IPNetwork()), rate.PerMinute(10)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many login attempts. Please try again later."))
		}
		return web.Fail(err)
	}
	// One answer for an unknown email and one without passkeys, so the
	// endpoint doesn't tell who has an account.
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Where("email", "=", form.Email).First(r)
	if err != nil {
		if db.IsNotFound(err) {
			return i18n.Invalid(r, "email", "Passkey sign-in isn't available for this email.")
		}
		return web.Fail(err)
	}
	wu, err := passkeys.LoadUser(r, user)
	if err != nil {
		return web.Fail(err)
	}
	if len(wu.WebAuthnCredentials()) == 0 {
		return i18n.Invalid(r, "email", "Passkey sign-in isn't available for this email.")
	}
	wa, err := passkeys.New(r)
	if err != nil {
		return web.Fail(err)
	}
	options, session, err := wa.BeginLogin(wu)
	if err != nil {
		return web.Fail(err)
	}
	if err := passkeys.PutSession(r, passkeys.SessionLoginKey(), session); err != nil {
		return web.Fail(err)
	}
	r.Session().Put("webauthn:login_user", user.ID)
	r.Session().Put("webauthn:login_email", user.Email)
	return web.JSON(options)
}

// ConditionalLoginOptions starts a discoverable login for the browser's
// autofill prompt, so it needs no email.
func ConditionalLoginOptions(r *web.Request) *web.Response {
	if _, err := rate.Attempt(r, tenancy.Key(r, "passkey-conditional:"+r.IPNetwork()), rate.PerMinute(20)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Too many login attempts. Please try again later."))
		}
		return web.Fail(err)
	}
	wa, err := passkeys.New(r)
	if err != nil {
		return web.Fail(err)
	}
	options, session, err := wa.BeginDiscoverableMediatedLogin(protocol.MediationConditional)
	if err != nil {
		return web.Fail(err)
	}
	if err := passkeys.PutSession(r, passkeys.SessionLoginKey(), session); err != nil {
		return web.Fail(err)
	}
	r.Session().Forget("webauthn:login_user")
	r.Session().Forget("webauthn:login_email")
	return web.JSON(options)
}

func LoginFinish(r *web.Request) *web.Response {
	session, err := passkeys.TakeSession(r, passkeys.SessionLoginKey())
	if err != nil {
		return web.Fail(err)
	}
	if len(session.UserID) == 0 {
		return discoverableLoginFinish(r, session)
	}
	userID, ok := sessionUserID(r)
	email := sessionLoginEmail(r)
	if !ok {
		if email != "" {
			seclog.FromRequest(r, models.SecPasskeyFailed, nil, email, map[string]any{"phase": "login", "reason": "session_expired"})
		}
		return i18n.Invalid(r, "email", "Passkey login session expired.")
	}
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Find(r, userID)
	if err != nil {
		if email != "" {
			seclog.FromRequest(r, models.SecPasskeyFailed, &userID, email, map[string]any{"phase": "login"})
		}
		return web.Fail(err)
	}
	wu, err := passkeys.LoadUser(r, user)
	if err != nil {
		return web.Fail(err)
	}
	wa, err := passkeys.New(r)
	if err != nil {
		return web.Fail(err)
	}
	cred, err := wa.FinishLogin(wu, *session, r.Request)
	if err != nil {
		seclog.FromRequest(r, models.SecPasskeyFailed, &user.ID, user.Email, map[string]any{"phase": "login"})
		return web.Fail(err)
	}
	_ = passkeys.UpdateCredential(r, cred)
	seclog.FromRequest(r, models.SecPasskeyLogin, &user.ID, user.Email, nil)
	return loginflow.AfterCredential(r, &user, true, "passkey")
}

func discoverableLoginFinish(r *web.Request, session *webauthn.SessionData) *web.Response {
	wa, err := passkeys.New(r)
	if err != nil {
		return web.Fail(err)
	}
	var found *passkeys.User
	var hint *models.User
	user, cred, err := wa.FinishPasskeyLogin(func(rawID, userHandle []byte) (webauthn.User, error) {
		u, err := passkeys.DiscoverUser(r, rawID, userHandle)
		found = u
		if u == nil {
			hint = passkeys.AccountHint(r, rawID, userHandle)
		}
		return u, err
	}, *session, r.Request)
	if err != nil {
		var id *int64
		var email string
		switch {
		case found != nil:
			id, email = &found.ID, found.Email
		case hint != nil:
			id, email = &hint.ID, hint.Email
		}
		seclog.FromRequest(r, models.SecPasskeyFailed, id, email, map[string]any{"phase": "login"})
		return web.Fail(err)
	}
	account := user.(*passkeys.User).User
	_ = passkeys.UpdateCredential(r, cred)
	seclog.FromRequest(r, models.SecPasskeyLogin, &account.ID, account.Email, nil)
	return loginflow.AfterCredential(r, &account, true, "passkey")
}

func sessionUserID(r *web.Request) (int64, bool) {
	if id, ok := r.Session().Pull[int64]("webauthn:login_user"); ok {
		return id, true
	}
	switch v := r.Session().Get("webauthn:login_user").(type) {
	case float64:
		r.Session().Forget("webauthn:login_user")
		return int64(v), true
	case int:
		r.Session().Forget("webauthn:login_user")
		return int64(v), true
	default:
		return 0, false
	}
}

func sessionLoginEmail(r *web.Request) string {
	if email, ok := r.Session().Pull[string]("webauthn:login_email"); ok {
		return email
	}
	if email, ok := r.Session().Get("webauthn:login_email").(string); ok {
		r.Session().Forget("webauthn:login_email")
		return email
	}
	return ""
}
