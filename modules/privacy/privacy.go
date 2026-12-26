// Package privacy is the foundation module that masks customers' phone
// numbers, emails and bank accounts in a workspace that turns it on. Modules
// mask what they show by the reader's Policy (For, or ForAPI in /api/v1), and
// call Register so people with PermReveal can see one value at a time, logged.
package privacy

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
	"app/internal/module"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
	"app/modules/settings"
	"app/oplog"
	"app/seclog"
)

const (
	// KeyPrivacy is the setting holding a workspace's config, as JSON.
	KeyPrivacy = "privacy"
	PermReveal = "privacy.reveal"
)

// Policy says which kinds of customer data are masked.
type Policy struct {
	Phone   bool `json:"phone"`
	Email   bool `json:"email"`
	Account bool `json:"account"`
}

func (p Policy) MaskPhone(phone string) string    { return maskIf(p.Phone, phone, Phone) }
func (p Policy) MaskEmail(email string) string    { return maskIf(p.Email, email, Email) }
func (p Policy) MaskAccount(number string) string { return maskIf(p.Account, number, Account) }

func maskIf(on bool, value string, mask func(string) string) string {
	if on {
		return mask(value)
	}
	return value
}

// config is what a workspace set: what is masked, and the ids of the people
// who see everything whole.
type config struct {
	Policy
	Exempt []int64 `json:"exempt"`
}

func load(ctx context.Context) (config, error) {
	var c config
	raw, err := settings.Get(ctx, KeyPrivacy, "{}")
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal([]byte(raw), &c)
}

// Workspace is what ctx's workspace masks, whoever looks. The platform's
// console masks nothing: it pays out to the accounts it sees. A failed read
// masks everything, rather than show what should be hidden.
func Workspace(ctx context.Context) Policy {
	return visible(ctx, func(config) bool { return false })
}

// For is what to mask on a console page for the signed-in user.
func For(ctx context.Context) Policy {
	return visible(ctx, func(c config) bool {
		user := authz.User(ctx)
		return user != nil && slices.Contains(c.Exempt, user.ID)
	})
}

// ForAPI is what to mask in /api/v1: everything the workspace masks, unless the
// caller has PermReveal. The people a workspace exempts need it as well, or a
// token made without that scope would still give whole values.
func ForAPI(ctx context.Context) Policy {
	if authz.Can(ctx, PermReveal) {
		return Policy{}
	}
	return Workspace(ctx)
}

func visible(ctx context.Context, exempt func(config) bool) Policy {
	if tenancy.ScopeOf(ctx) != module.Tenant {
		return Policy{}
	}
	c, err := load(ctx)
	if err != nil {
		return Policy{Phone: true, Email: true, Account: true}
	}
	if exempt(c) {
		return Policy{}
	}
	return c.Policy
}

// Source is a kind of record with masked fields.
type Source struct {
	Type string
	// Allow reports whether the reader may open such records at all.
	Allow func(ctx context.Context) bool
	// Fields are the record's whole values by the field name pages use.
	Fields func(ctx context.Context, id int64) (map[string]string, error)
}

var sources = map[string]Source{}

// Register adds a source; call it from the owning package's init.
func Register(s Source) { sources[s.Type] = s }

type revealForm struct {
	Type  string `json:"type"`
	ID    int64  `json:"id"`
	Field string `json:"field"`
}

func (f *revealForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Type, rule.Required, rule.Max(50)),
		rule.Field(&f.ID, rule.Required),
		rule.Field(&f.Field, rule.Required, rule.Max(50)),
	)
}

// RevealStore answers one field's whole value and records who asked for it.
func RevealStore(r *web.Request) *web.Response {
	form, err := r.Validate[revealForm]()
	if err != nil {
		return web.Fail(err)
	}
	source, ok := sources[form.Type]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	if !source.Allow(r) {
		return web.Abort(http.StatusForbidden)
	}
	fields, err := source.Fields(r, form.ID)
	if db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	value, ok := fields[form.Field]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	user := authz.User(r)
	seclog.FromRequest(r, models.SecDataRevealed, &user.ID, user.Email, map[string]any{
		"type": form.Type, "id": form.ID, "field": form.Field,
	})
	return web.JSON(map[string]string{"value": value}).WithHeader("Cache-Control", "no-store")
}

var settingsSection = module.Section{
	Page:  "settings",
	Label: "Privacy",
	Props: func(r *web.Request) (any, error) {
		c, err := load(r)
		if err != nil {
			return nil, err
		}
		users, err := staff(r).OrderBy("name").Get(r)
		if err != nil {
			return nil, err
		}
		// Only who may change the list needs everyone to pick from.
		editable := authz.Can(r, "settings.manage") && authz.Can(r, "security.manage")
		accounts, exempt := []map[string]any{}, []int64{}
		for _, u := range users {
			listed := slices.Contains(c.Exempt, u.ID)
			if listed {
				exempt = append(exempt, u.ID)
			}
			if listed || editable {
				accounts = append(accounts, map[string]any{"id": u.ID, "name": u.Name, "email": u.Email})
			}
		}
		return map[string]any{
			"privacy":  settingsForm{Phone: c.Phone, Email: c.Email, Account: c.Account, Exempt: exempt},
			"accounts": accounts,
		}, nil
	},
}

func staff(ctx context.Context) *model.Builder[models.User] {
	return model.Query[models.User]().Scope(softdelete.Alive[models.User]).WhereNull("disabled_at")
}

type settingsForm struct {
	Phone   bool    `json:"phone"`
	Email   bool    `json:"email"`
	Account bool    `json:"account"`
	Exempt  []int64 `json:"exempt"`
}

func (f *settingsForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Exempt, rule.Max(200), rule.Func(f.exemptAreStaff)))
}

func (f *settingsForm) exemptAreStaff(ctx context.Context, field validation.Field) error {
	ids := slices.Compact(slices.Sorted(slices.Values(f.Exempt)))
	found, err := staff(ctx).WhereIn("id", ids).Count(ctx)
	if err != nil {
		return err
	}
	if found != len(ids) {
		return field.Fail("Choose accounts of this console.")
	}
	return nil
}

// UpdateSettings sets what the workspace masks, and for whom it doesn't.
func UpdateSettings(r *web.Request) *web.Response {
	form, err := r.Validate[settingsForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := load(r)
	if err != nil {
		return web.Fail(err)
	}
	after := config{Policy: Policy{Phone: form.Phone, Email: form.Email, Account: form.Account}, Exempt: form.Exempt}
	raw, err := json.Marshal(after)
	if err != nil {
		return web.Fail(err)
	}
	if err := settings.Put(r, KeyPrivacy, string(raw)); err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, before.changes(), after.changes())
	i18n.Flash(r, "status", "Settings saved.")
	return web.Redirect(tenancy.Path(r, "/settings"))
}

// changes names the switches so that the log doesn't redact them as contacts.
func (c config) changes() map[string]any {
	return map[string]any{"mask_phones": c.Phone, "mask_emails": c.Email, "mask_accounts": c.Account, "exempt": c.Exempt}
}
