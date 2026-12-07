package seeders

import (
	"context"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/internal/module"
	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
	"app/modules/payments"
)

var All = []laravel.Seeder{
	{Name: "database", Run: database},
}

// database seeds the default database for local development. With tenancy
// off it is the only tenant: tenant permissions, demo accounts and module
// sample data. With tenancy on it is the platform database: platform
// permissions and operator accounts only; tenants get their data when created.
func database(ctx context.Context) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if tenancy.Enabled(ctx) {
			if err := actions.SyncPermissions(ctx, module.Platform); err != nil {
				return err
			}
			if err := demoUsers(ctx, "viewer"); err != nil {
				return err
			}
			// Platform payment products for tenant grants / billing samples.
			if err := payments.SeedDemo(ctx); err != nil {
				return fmt.Errorf("seed module payments: %w", err)
			}
			return nil
		}

		if err := actions.SyncPermissions(ctx, module.Tenant); err != nil {
			return err
		}
		if err := demoUsers(ctx, "editor"); err != nil {
			return err
		}
		if err := demoDepartments(ctx); err != nil {
			return err
		}
		for _, m := range module.All() {
			if m.Demo == nil {
				continue
			}
			if err := m.Demo(ctx); err != nil {
				return fmt.Errorf("seed module %s: %w", m.Name, err)
			}
		}
		return nil
	})
}

// demoDepartments creates a small tree and puts demo@example.com in Sales,
// unless departments already exist.
func demoDepartments(ctx context.Context) error {
	exists, err := model.Query[models.Department]().Exists(ctx)
	if err != nil || exists {
		return err
	}
	head, err := actions.CreateDepartment(ctx, actions.DepartmentInput{Name: "Head office"})
	if err != nil {
		return err
	}
	sales, err := actions.CreateDepartment(ctx, actions.DepartmentInput{Name: "Sales", ParentID: &head.ID, Position: 1})
	if err != nil {
		return err
	}
	if _, err := actions.CreateDepartment(ctx, actions.DepartmentInput{Name: "Engineering", ParentID: &head.ID, Position: 2}); err != nil {
		return err
	}
	_, err = model.Query[models.User]().Where("email", "=", "demo@example.com").Update(ctx, db.Values{"department_id": sales.ID})
	return err
}

// demoUsers creates admin@example.com and demo@example.com, whose role is demoRole.
// Existing users are left alone so production deploys that re-run seed never reset passwords.
func demoUsers(ctx context.Context, demoRole string) error {
	demo := []struct {
		name, email, password, role string
	}{
		{"Admin", "admin@example.com", "Admin123", models.AdminRole},
		{"Demo", "demo@example.com", "Demo1234", demoRole},
	}

	for _, d := range demo {
		exists, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Where("email", "=", d.email).Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			continue
		}

		role, err := model.Query[models.Role]().Scope(softdelete.Alive[models.Role]).Where("slug", "=", d.role).First(ctx)
		if err != nil {
			return err
		}
		if _, err := actions.CreateUser(ctx, actions.UserInput{
			Name: d.name, Email: d.email, Password: d.password, RoleIDs: []int64{role.ID},
		}); err != nil {
			return err
		}
	}
	return nil
}
