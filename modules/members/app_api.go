package members

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/loginsec"
	"app/internal/pwned"
	"app/modules/orders"
)

// The app API (/api/public/v1/members/...) is the member pages for mobile
// apps, H5 and mini programs: the same sign-in, account and orders, with a
// bearer token in place of the session. It has no captcha, which an app
// can't show; the per-address and per-number limits stand in for it.

func issued(r *web.Request, m *Member, device string) *web.Response {
	token, err := issueToken(r, m, device)
	if err != nil {
		return web.Fail(err)
	}
	return web.Created(map[string]any{"token": token, "token_type": "Bearer", "member": accountView(m)})
}

type appLoginForm struct {
	Email      string `json:"email" transform:"lowercase"`
	Password   string `json:"password"`
	DeviceName string `json:"device_name"`
}

func (f *appLoginForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required.Message("Email is required."), rule.Email.Message("Enter a valid email.")),
		rule.Field(&f.Password, rule.Required.Message("Password is required.")),
		rule.Field(&f.DeviceName, rule.Max(100)),
	)
}

// AppTokenStore signs a member in with email and password.
func AppTokenStore(r *web.Request) *web.Response {
	form, err := r.Validate[appLoginForm]()
	if err != nil {
		return web.Fail(err)
	}
	member, res := passwordLogin(r, form.Email, form.Password)
	if res != nil {
		return res
	}
	return issued(r, member, form.DeviceName)
}

type appRegisterForm struct {
	Name       string `json:"name"`
	Email      string `json:"email" transform:"lowercase"`
	Password   string `json:"password"`
	DeviceName string `json:"device_name"`
}

func (f *appRegisterForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required.Message("Name is required."), rule.Max(120).Message("Name must not be greater than 120 characters.")),
		rule.Field(&f.Email, rule.Required.Message("Email is required."), rule.Email.Message("Enter a valid email."),
			rule.Max(255).Message("Email must not be greater than 255 characters."), emailUnique(0)),
		rule.Field(&f.Password, rule.Required.Message("Password is required."), rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password),
		rule.Field(&f.DeviceName, rule.Max(100)),
	)
}

// AppRegisterStore creates a member and signs them in; until they open the
// emailed link, /me says so and orders are refused.
func AppRegisterStore(r *web.Request) *web.Response {
	form, err := r.Validate[appRegisterForm]()
	if err != nil {
		return web.Fail(err)
	}
	member, res := signUp(r, form.Name, form.Email, form.Password)
	if res != nil {
		return res
	}
	return issued(r, member, form.DeviceName)
}

// AppPhoneCodeStore texts a sign-in code.
func AppPhoneCodeStore(r *web.Request) *web.Response {
	texter := phoneTexter(r)
	if texter == nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[phoneBindCodeForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, res := sendLoginCode(r, texter, form.Phone); res != nil {
		return res
	}
	return web.NoContent()
}

type appPhoneLoginForm struct {
	Phone      string `json:"phone"`
	Code       string `json:"code"`
	DeviceName string `json:"device_name"`
}

func (f *appPhoneLoginForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Phone, rule.Required.Message("Phone number is required."), rule.Max(32)),
		rule.Field(&f.Code, rule.Required.Message("Enter the code we texted you."), rule.Max(12)),
		rule.Field(&f.DeviceName, rule.Max(100)),
	)
}

// AppPhoneTokenStore signs in (or up) with a texted code.
func AppPhoneTokenStore(r *web.Request) *web.Response {
	texter := phoneTexter(r)
	if texter == nil {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[appPhoneLoginForm]()
	if err != nil {
		return web.Fail(err)
	}
	member, res := phoneLogin(r, texter, form.Phone, form.Code)
	if res != nil {
		return res
	}
	return issued(r, member, form.DeviceName)
}

// AppTokenDestroy signs this app out.
func AppTokenDestroy(r *web.Request) *web.Response {
	if t := currentToken(r); t != nil {
		if err := model.Delete(r, t); err != nil {
			return web.Fail(err)
		}
	}
	return web.NoContent()
}

func AppMeShow(r *web.Request) *web.Response {
	return web.JSON(accountView(Current(r)))
}

type appProfileForm struct {
	Name string `json:"name"`
}

func (f *appProfileForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required.Message("Name is required."), rule.Max(120).Message("Name must not be greater than 120 characters.")))
}

func AppMeUpdate(r *web.Request) *web.Response {
	m := Current(r)
	form, err := r.Validate[appProfileForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := updateAccount(r, m, form.Name, ""); err != nil {
		return web.Fail(err)
	}
	m.Name = form.Name
	return web.JSON(accountView(m))
}

// AppRequireVerified refuses orders until something vouched for the member.
type AppRequireVerified struct{}

func (AppRequireVerified) Handle(r *web.Request, next web.Next) *web.Response {
	if !Current(r).verified() {
		return web.JSON(map[string]string{"message": "Verify your email first."}).WithStatus(http.StatusForbidden)
	}
	return next(r)
}

func AppOrderIndex(r *web.Request) *web.Response {
	rows, older, _, err := orderPage(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"data": rows, "next_before": older})
}

func AppOrderShow(r *web.Request) *web.Response {
	order, err := orders.MemberOrderNamed(r, Current(r).ID, r.PathValue("number"))
	if db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(order)
}

func AppOrderStore(r *web.Request) *web.Response {
	placed, res := placeOrder(r)
	if res != nil {
		return res
	}
	return web.Created(placed)
}
