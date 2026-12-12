package members

import (
	"errors"
	"strings"

	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/loginsec"
	"app/internal/pwned"
	"app/internal/queryutil"
)

type IndexQuery struct {
	Q      string `json:"q"`
	Status string `json:"status" transform:"lowercase"`
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Q, rule.Max(100)),
		rule.Field(&q.Status, rule.In("", StatusActive, StatusDisabled)),
	)
}

type Form struct {
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Email    string `json:"email" transform:"lowercase"`
	Note     string `json:"note"`
	Status   string `json:"status" transform:"lowercase"`
	Password string `json:"password"`
	memberID int64
}

func (f *Form) Rules() validation.Rules {
	fields := []validation.FieldRules{
		rule.Field(&f.Name, rule.Required.Message(i18n.Msg("validation.name_required")), rule.Max(120).Message(i18n.Msg("validation.name_max"))),
		rule.Field(&f.Phone, rule.Max(32)),
		rule.Field(&f.Email, rule.Max(255).Message(i18n.Msg("validation.email_max")), rule.Email.Message(i18n.Msg("validation.email_invalid"))),
		rule.Field(&f.Note, rule.Max(500)),
		rule.Field(&f.Status, rule.Required, rule.In(StatusActive, StatusDisabled)),
		rule.Field(&f.Password, rule.Max(255).Message(i18n.Msg("validation.password_max"))),
	}
	if strings.TrimSpace(f.Email) != "" {
		fields = append(fields, rule.Field(&f.Email, emailUnique(f.memberID)))
	}
	if f.Password != "" {
		fields = append(fields,
			rule.Field(&f.Email, rule.Required.Message(i18n.Msg("validation.email_required"))),
			rule.Field(&f.Password, rule.Password, loginsec.MinLength, pwned.NotBreached, hash.Password),
		)
	}
	return validation.For(f, fields...)
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	query := model.Query[Member]().OrderByDesc("id")
	term := strings.TrimSpace(q.Q)
	if term != "" {
		pattern := queryutil.EscapeLike(term) + "%"
		query = query.WhereGroup(func(g *model.Builder[Member]) *model.Builder[Member] {
			return g.WhereLike("name", pattern, false).
				OrWhereLike("phone", pattern, false).
				OrWhereLike("email", pattern, false)
		})
	}
	if q.Status != "" {
		query = query.Where("status", "=", q.Status)
	}
	rows, err := query.Paginate(r, queryutil.Page(r, 15))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/members/Index", inertia.Props{
		"items": rows.WithQueryString().Map(func(m Member) Member {
			m.CanSignIn = m.maySignIn()
			return m
		}),
		"q":      term,
		"status": q.Status,
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return i18n.Fail(r, err)
	}
	if _, err := create(r, &form); errors.Is(err, errLimit) {
		return i18n.Invalid(r, "name", "members.plan_limit_upgrade")
	} else if err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "members.created")
	return web.RedirectRoute("members.index")
}

func Update(r *web.Request) *web.Response {
	row, err := model.FromRoute[Member](r, "member")
	if err != nil {
		return web.Fail(err)
	}
	form := Form{memberID: row.ID}
	if err := r.ValidateInto(&form); err != nil {
		return i18n.Fail(r, err)
	}
	if err := update(r, &row, &form); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "members.updated")
	return web.RedirectRoute("members.index")
}

func Destroy(r *web.Request) *web.Response {
	row, err := model.FromRoute[Member](r, "member")
	if err != nil {
		return web.Fail(err)
	}
	if err := destroy(r, &row); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "members.deleted")
	return web.RedirectRoute("members.index")
}
