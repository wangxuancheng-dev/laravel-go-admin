package twofactor

import (
	"encoding/json"
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/authz"
	"app/internal/i18n"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/internal/totp"
	"app/models"
	"app/seclog"
	"app/services"
)

const (
	sessionUserID   = "two_factor:id"
	sessionRemember = "two_factor:remember"
	sessionConsole  = "two_factor:console"
	sessionSetup    = "two_factor:setup"
)

func Challenge(r *web.Request) *web.Response {
	if _, ok := pendingID(r); !ok {
		return web.RedirectRoute("login")
	}
	return inertia.Render("auth/TwoFactorChallenge", nil)
}

type ChallengeForm struct {
	Code string `json:"code"`
}

func (f *ChallengeForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Code, rule.Required, rule.Max(64)))
}

func Verify(r *web.Request) *web.Response {
	form, err := r.Validate[ChallengeForm]()
	if err != nil {
		return web.Fail(err)
	}
	id, ok := pendingID(r)
	if !ok {
		return web.RedirectRoute("login")
	}
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Find(r, id)
	if err != nil {
		clearPending(r)
		return web.RedirectRoute("login")
	}
	if user.IsDisabled() {
		clearPending(r)
		seclog.FromRequest(r, models.SecLoginFailed, &user.ID, user.Email, map[string]any{"reason": "disabled", "via": "two_factor"})
		return web.RedirectRoute("login")
	}
	ok, err = actions.VerifyTwoFactor(r, &user, form.Code)
	if tooMany, isLimit := errors.AsType[*rate.TooManyAttemptsError](err); isLimit {
		return web.Fail(tooMany.On("code", "Too many attempts. Please try again later."))
	}
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		seclog.FromRequest(r, models.SecTwoFactorFailed, &user.ID, user.Email, nil)
		return i18n.Invalid(r, "code", "The authentication code is invalid.")
	}
	remember, _ := r.Session().Get(sessionRemember).(bool)
	clearPending(r)
	if err := auth.Login(r, &user, remember); err != nil {
		return web.Fail(err)
	}
	tenancy.BindSession(r)
	actions.StampSession(r)
	seclog.FromRequest(r, models.SecTwoFactorSuccess, &user.ID, user.Email, nil)
	seclog.FromRequest(r, models.SecLoginSuccess, &user.ID, user.Email, map[string]any{"via": "two_factor"})
	return auth.RedirectIntendedRoute(authz.HomeRoute(r))
}

func Setup(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(401)
	}
	if user.HasTwoFactor() {
		i18n.Flash(r, "error", "Two-factor authentication is already enabled.")
		return web.Redirect(tenancy.Path(r, "/profile"))
	}
	setup, ok := pendingSetup(r, user.ID)
	if !ok {
		var err error
		if setup, err = actions.NewTwoFactorSetup(); err != nil {
			return web.Fail(err)
		}
		if err := putPendingSetup(r, user.ID, setup); err != nil {
			return web.Fail(err)
		}
	}
	return inertia.Render("admin/profile/TwoFactorSetup", inertia.Props{
		"secret":   setup.Secret,
		"uri":      totp.ProvisioningURI(setup.Secret, user.Email, config.From(r).App.Name),
		"recovery": setup.Recovery,
		"required": services.From(r).RequireTwoFactor(),
	})
}

type pendingSetupState struct {
	UserID int64 `json:"user_id"`
	actions.TwoFactorSetup
}

// pendingSetup is the setup this session last showed the user. It lives in the
// session, not on the account, so a reload, a second tab or a stray request
// that lands on the setup page can't swap the secret they already scanned.
func pendingSetup(r *web.Request, userID int64) (actions.TwoFactorSetup, bool) {
	raw, _ := r.Session().Get(sessionSetup).(string)
	var state pendingSetupState
	if raw == "" || json.Unmarshal([]byte(raw), &state) != nil || state.UserID != userID || state.Secret == "" {
		return actions.TwoFactorSetup{}, false
	}
	return state.TwoFactorSetup, true
}

func putPendingSetup(r *web.Request, userID int64, setup actions.TwoFactorSetup) error {
	raw, err := json.Marshal(pendingSetupState{UserID: userID, TwoFactorSetup: setup})
	if err != nil {
		return err
	}
	r.Session().Put(sessionSetup, string(raw))
	return nil
}

type ConfirmForm struct {
	Code        string `json:"code"`
	RecoveryAck bool   `json:"recovery_ack"`
}

func (f *ConfirmForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code, rule.Required, rule.Max(12)),
		rule.Field(&f.RecoveryAck, rule.Accepted),
	)
}

func Confirm(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(401)
	}
	form, err := r.Validate[ConfirmForm]()
	if err != nil {
		return web.Fail(err)
	}
	setup, ok := pendingSetup(r, user.ID)
	if !ok {
		return web.Redirect(tenancy.Path(r, "/profile/two-factor"))
	}
	if err := actions.ConfirmTwoFactor(r, user, setup, form.Code); err != nil {
		if errors.Is(err, actions.ErrTwoFactorEnabled) {
			r.Session().Forget(sessionSetup)
			i18n.Flash(r, "error", "Two-factor authentication is already enabled.")
			return web.Redirect(tenancy.Path(r, "/profile"))
		}
		if actions.IsInvalidOTP(err) {
			return i18n.Invalid(r, "code", "The authentication code is invalid.")
		}
		return web.Fail(err)
	}
	if err := actions.RevokeSessions(r, user); err != nil {
		return web.Fail(err)
	}
	r.Session().Forget(sessionSetup)
	i18n.Flash(r, "status", "Two-factor authentication enabled.")
	if services.From(r).RequireTwoFactor() {
		// They were held here on the way in; send them on to the console.
		return web.RedirectRoute(authz.HomeRoute(r))
	}
	return web.Redirect(tenancy.Path(r, "/profile"))
}

type DisableForm struct {
	Code string `json:"code"`
}

func (f *DisableForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Code, rule.Required, rule.Max(64)))
}

func Disable(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(401)
	}
	form, err := r.Validate[DisableForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.DisableTwoFactor(r, user, form.Code); err != nil {
		if errors.Is(err, actions.ErrTwoFactorRequired) {
			return i18n.Invalid(r, "code", "Two-factor authentication is required for every account.")
		}
		if actions.IsInvalidOTP(err) {
			return i18n.Invalid(r, "code", "The authentication code is invalid.")
		}
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("code", "Too many attempts. Please try again later."))
		}
		return web.Fail(err)
	}
	if err := actions.RevokeSessions(r, user); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Two-factor authentication disabled.")
	return web.Redirect(tenancy.Path(r, "/profile"))
}

func pendingID(r *web.Request) (int64, bool) {
	bound, _ := r.Session().Get(sessionConsole).(string)
	if bound == "" || bound != tenancy.Binding(r) {
		clearPending(r)
		return 0, false
	}
	switch v := r.Session().Get(sessionUserID).(type) {
	case int64:
		return v, true
	case float64:
		return int64(v), true
	case int:
		return int64(v), true
	default:
		return 0, false
	}
}

func clearPending(r *web.Request) {
	r.Session().Forget(sessionUserID, sessionRemember, sessionConsole)
}

// StartChallenge stores pending login after password succeeded.
func StartChallenge(r *web.Request, userID int64, remember bool) {
	r.Session().Put(sessionUserID, userID)
	r.Session().Put(sessionRemember, remember)
	r.Session().Put(sessionConsole, tenancy.Binding(r))
}
