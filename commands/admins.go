package commands

import (
	"context"
	"errors"
	"flag"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"app/actions"
	"app/internal/module"
	"app/internal/pwned"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
)

// CreateAdmin creates an administrator in the default database: the first
// platform operator when tenancy is on, or the only tenant's admin when it is off.
type CreateAdmin struct {
	name, email, password string
}

func (*CreateAdmin) Name() string { return "admin:create" }
func (*CreateAdmin) Description() string {
	return "Create an administrator (a platform operator when tenancy is on)"
}

func (a *CreateAdmin) Flags(flags *flag.FlagSet) {
	flags.StringVar(&a.name, "name", "", "The administrator's `name`")
	flags.StringVar(&a.email, "email", "", "The administrator's `email` address")
	flags.StringVar(&a.password, "password", "", "The `password`; asked for when omitted")
}

func (a *CreateAdmin) Run(ctx context.Context, c *console.Console) error {
	var err error
	if a.name == "" {
		if a.name, err = c.Ask(ctx, "Name", console.Required()); err != nil {
			return err
		}
	}
	if a.email == "" {
		if a.email, err = c.Ask(ctx, "Email", console.Required()); err != nil {
			return err
		}
	}
	if a.password == "" {
		if a.password, err = c.Secret(ctx, "Password (8+ chars, upper, lower, number)", console.Required()); err != nil {
			return err
		}
	}
	email := strings.ToLower(strings.TrimSpace(a.email))
	if err := validateAdminPassword(ctx, a.password); err != nil {
		return err
	}

	taken, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Where("email", "=", email).Exists(ctx)
	if err != nil {
		return err
	}
	if taken {
		return errors.New("a user with that email already exists")
	}

	scope := module.Tenant
	if tenancy.Enabled(ctx) {
		scope = module.Platform
	}
	if err := actions.SyncPermissions(ctx, scope); err != nil {
		return err
	}
	role, err := model.Query[models.Role]().Scope(softdelete.Alive[models.Role]).Where("slug", "=", models.AdminRole).First(ctx)
	if err != nil {
		return err
	}
	if _, err := actions.CreateUser(ctx, actions.UserInput{
		Name: a.name, Email: email, Password: a.password, RoleIDs: []int64{role.ID},
	}); err != nil {
		return err
	}

	c.Info("Administrator " + email + " created for the " + string(scope) + " console.")
	return nil
}

type adminPassword struct {
	Password string `json:"password"`
}

func (f *adminPassword) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Password, rule.Required, rule.Password, pwned.NotBreached, hash.Password),
	)
}

func validateAdminPassword(ctx context.Context, password string) error {
	errs, err := validation.Validate(ctx, &adminPassword{Password: password})
	if err != nil {
		return err
	}
	if len(errs) == 0 {
		return nil
	}
	return errors.New(strings.Join(errs[0].Messages, " "))
}
