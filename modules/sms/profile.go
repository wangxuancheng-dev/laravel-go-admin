package sms

import (
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/module"
	"app/internal/tenancy"
	"app/models"
	"app/oplog"
)

// BindCodeForm asks for a code to prove the number is the account's own.
type BindCodeForm struct {
	Phone string `json:"phone"`
}

func (f *BindCodeForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Phone, rule.Required, rule.Max(30), rule.Func(validPhone)))
}

type BindForm struct {
	Phone string `json:"phone"`
	Code  string `json:"code"`
}

func (f *BindForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Phone, rule.Required, rule.Max(30), rule.Func(validPhone)),
		rule.Field(&f.Code, rule.Required, rule.Max(12)),
	)
}

func profileEnabled(r *web.Request) bool {
	return loginEnabled(r) || resetEnabled(r)
}

// StoreBindCode texts a code to the number. It sends whoever holds the number
// now: the code proves control, and a number held by another account is
// refused only when the code comes back.
func StoreBindCode(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || !profileEnabled(r) {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[BindCodeForm]()
	if err != nil {
		return web.Fail(err)
	}
	phone := normalized(r, form.Phone)
	if res := throttleSend(r, phone); res != nil {
		return res
	}
	if res := textCode(r, purposeBind, bindSubject(user.ID, phone), phone); res != nil {
		return res
	}
	i18n.Flash(r, "status", "We've texted a code to that number.")

	return web.Redirect(tenancy.Path(r, "/profile"))
}

// UpdatePhone saves the number once its code is entered.
func UpdatePhone(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil || !profileEnabled(r) {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[BindForm]()
	if err != nil {
		return web.Fail(err)
	}
	phone := normalized(r, form.Phone)
	if res := throttleCheck(r, phone); res != nil {
		return res
	}

	ok, err := codesFor(r, purposeBind, bindSubject(user.ID, phone)).Verify(r, form.Code)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return i18n.Invalid(r, "code", "The code is invalid or has expired.")
	}
	before, err := phoneOf(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	free, err := bind(r, user.ID, phone)
	if err != nil {
		return web.Fail(err)
	}
	if !free {
		return i18n.Invalid(r, "phone", "That number belongs to another account.")
	}
	oplog.SetChanges(r, map[string]any{"phone": mask(before)}, map[string]any{"phone": mask(phone)})
	i18n.Flash(r, "status", "Phone number saved.")

	return web.Redirect(tenancy.Path(r, "/profile"))
}

func DestroyPhone(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Abort(http.StatusNotFound)
	}
	before, err := phoneOf(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if err := unbind(r, user.ID); err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, map[string]any{"phone": mask(before)}, map[string]any{"phone": ""})
	i18n.Flash(r, "status", "Phone number removed.")

	return web.Redirect(tenancy.Path(r, "/profile"))
}

// profileSection is the number form on Profile.
var profileSection = module.Section{
	Page: "profile",
	Props: func(r *web.Request) (any, error) {
		user := models.CurrentUser(r)
		if user == nil || !profileEnabled(r) {
			return nil, nil
		}
		phone, err := phoneOf(r, user.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"phone":     mask(phone),
			"has_phone": phone != "",
			"login":     loginEnabled(r),
		}, nil
	},
}
