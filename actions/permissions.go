package actions

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/module"
	"app/internal/softdelete"
	"app/models"
)

var adminRole = module.Role{Slug: models.AdminRole, Name: "Administrator", Description: "Full access"}

// SyncPermissions creates the default roles and the registered permissions of
// scopes that are missing. A new permission goes to admin and the roles its
// module names; grants an operator changed later are left alone. Every tenant
// migration runs it.
func SyncPermissions(ctx context.Context, scopes ...module.Scope) error {
	roles := map[string]models.Role{}
	for _, scope := range scopes {
		for _, def := range append([]module.Role{adminRole}, module.Roles(scope)...) {
			role, err := model.Query[models.Role]().
				Scope(softdelete.Alive[models.Role]).
				Where("slug", "=", def.Slug).
				First(ctx)
			if err != nil {
				if !db.IsNotFound(err) {
					return err
				}
				var desc *string
				if def.Description != "" {
					desc = &def.Description
				}
				role = models.Role{Slug: def.Slug, Name: def.Name, Description: desc, DataScope: models.DataScopeAll}
				if err := model.Create(ctx, &role); err != nil {
					return err
				}
			}
			roles[def.Slug] = role
		}
	}

	for _, scope := range scopes {
		for _, def := range module.Permissions(ctx, scope) {
			permission, created, err := model.FirstOrCreate[models.Permission](ctx,
				db.Values{"slug": def.Slug},
				db.Values{"name": def.Name, "group": def.Group},
			)
			if err != nil {
				return err
			}
			if !created {
				continue
			}
			for _, slug := range append([]string{models.AdminRole}, def.Roles...) {
				role, ok := roles[slug]
				if !ok {
					return fmt.Errorf("actions: permission %s granted to unknown role %s", def.Slug, slug)
				}
				if err := model.AttachTo(ctx, &role, "permissions", permission.ID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
