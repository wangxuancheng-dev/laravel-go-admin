package members

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/tenancy"
	"app/mails"
	"app/modules/orders"
)

const (
	accountRecentOrders = 5
	ordersPerPage       = 20
	emailChangeLifetime = time.Hour
)

func AccountShow(r *web.Request) *web.Response {
	m := Current(r)
	recent, err := orders.ForMember(r, m.ID, accountRecentOrders)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("public/members/Account", inertia.Props{
		"member":      accountView(m),
		"orders":      recent,
		"phone_login": phoneLoginEnabled(r),
	})
}

func accountView(m *Member) map[string]any {
	return map[string]any{
		"id": m.ID, "name": m.Name, "email": m.Email, "phone": m.Phone,
		"email_verified": m.EmailVerifiedAt != nil, "phone_verified": m.PhoneVerifiedAt != nil,
		"has_password": m.Password != "", "provider": m.Provider,
		"created_at": m.CreatedAt,
	}
}

type ordersQuery struct {
	Before int64 `query:"before"`
}

// OrdersIndex pages through the member's orders, newest first.
func OrdersIndex(r *web.Request) *web.Response {
	rows, older, q, err := orderPage(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("public/members/Orders", inertia.Props{"orders": rows, "older": older, "paged": q.Before > 0})
}

// orderPage is one page of the member's orders, newest first, and the id
// to ask for the next (older) page with, nil on the last.
func orderPage(r *web.Request) ([]orders.MemberOrder, *int64, ordersQuery, error) {
	q, err := r.Query[ordersQuery]()
	if err != nil {
		return nil, nil, q, err
	}
	rows, err := orders.MemberOrdersBefore(r, Current(r).ID, q.Before, ordersPerPage+1)
	if err != nil {
		return nil, nil, q, err
	}
	var older *int64
	if len(rows) > ordersPerPage {
		rows = rows[:ordersPerPage]
		older = &rows[ordersPerPage-1].ID
	}
	return rows, older, q, nil
}

func OrderShow(r *web.Request) *web.Response {
	order, err := orders.MemberOrderNamed(r, Current(r).ID, r.PathValue("number"))
	if db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("public/members/Order", inertia.Props{"order": order})
}

type emailForm struct {
	Email           string `json:"email" transform:"lowercase"`
	CurrentPassword string `json:"current_password"`
	hasPassword     bool
	ignoreID        int64
}

func (f *emailForm) Rules() validation.Rules {
	fields := []validation.FieldRules{
		rule.Field(&f.Email, rule.Required.Message("Email is required."), rule.Email.Message("Enter a valid email."),
			rule.Max(255).Message("Email must not be greater than 255 characters."), emailUnique(f.ignoreID)),
	}
	if f.hasPassword {
		fields = append(fields, rule.Field(&f.CurrentPassword, rule.Required.Message("Current password is required.")))
	}
	return validation.For(f, fields...)
}

// EmailUpdate mails a confirmation link to the new address; the email
// changes only once the link is opened, so a typo can't lock anyone out.
func EmailUpdate(r *web.Request) *web.Response {
	m := Current(r)
	form := &emailForm{hasPassword: m.Password != "", ignoreID: m.ID}
	if err := r.ValidateInto(form); err != nil {
		return web.Fail(err)
	}
	if m.Password != "" && !hash.Check(form.CurrentPassword, m.Password) {
		return i18n.Invalid(r, "current_password", "The current password is incorrect.")
	}
	if form.Email == m.Email {
		return i18n.Invalid(r, "email", "That is already your email.")
	}
	if res := throttleMemberAuthMail(r); res != nil {
		return res
	}
	if err := sendEmailChange(r, m.ID, form.Email); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "We sent a confirmation link to :email.", "email", form.Email)
	return web.RedirectRoute("public.members.account")
}

type emailChange struct {
	MemberID int64  `json:"member_id"`
	Email    string `json:"email"`
}

func sendEmailChange(ctx context.Context, memberID int64, email string) error {
	token := str.Random(64)
	link, err := urls.Route(ctx, "public.members.email.confirm", "token", token)
	if err != nil {
		return err
	}
	store := tenancy.Cache(ctx)
	key := emailChangeKey(token)
	if err := store.Put(ctx, key, emailChange{MemberID: memberID, Email: email}, emailChangeLifetime); err != nil {
		return err
	}
	letter := mails.Verification(ctx, link, int(emailChangeLifetime.Minutes()))
	if err := mails.SenderFor(ctx).Queue(ctx, mail.Addr(email), letter); err != nil {
		_ = store.Forget(ctx, key)
		return err
	}
	return nil
}

// EmailConfirm spends a change link. It works signed out too, since the
// link is often opened on another device.
func EmailConfirm(r *web.Request) *web.Response {
	change, ok, err := tenancy.Cache(r).Pull[emailChange](r, emailChangeKey(r.PathValue("token")))
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		i18n.Flash(r, "error", "This confirmation link is invalid or has expired.")
		return web.RedirectRoute("public.members.login")
	}
	member, err := model.Query[Member]().Find(r, change.MemberID)
	if db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	taken, err := model.Query[Member]().Where("email", "=", change.Email).Where("id", "<>", member.ID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if taken {
		i18n.Flash(r, "error", "That email is already in use.")
		return web.RedirectRoute("public.members.account")
	}
	now := date.Now(r)
	if err := model.Update(r, &member, db.Values{"email": change.Email, "email_verified_at": now}); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Your email is now :email.", "email", change.Email)
	return web.RedirectRoute("public.members.account")
}

func emailChangeKey(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return "member_email_change:" + hex.EncodeToString(sum[:])
}
