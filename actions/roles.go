package actions

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

type RoleInput struct {
	Name          string
	Slug          string
	Description   *string
	DataScope     string
	PermissionIDs []int64
}

func CreateRole(ctx context.Context, in RoleInput) (models.Role, error) {
	role := models.Role{Name: in.Name, Slug: in.Slug, Description: in.Description, DataScope: dataScope(in.DataScope)}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := model.Create(ctx, &role); err != nil {
			return err
		}
		_, err := model.Sync(ctx, &role, "permissions", in.PermissionIDs)
		return err
	})
	return role, err
}

func UpdateRole(ctx context.Context, role *models.Role, in RoleInput) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		err := model.Update(ctx, role, db.Values{
			"name":        in.Name,
			"slug":        in.Slug,
			"description": in.Description,
			"data_scope":  dataScope(in.DataScope),
		})
		if err != nil {
			return err
		}
		_, err = model.Sync(ctx, role, "permissions", in.PermissionIDs)
		return err
	})
}

// dataScope defaults a role to seeing every record, as it did before it had a scope.
func dataScope(scope string) string {
	if scope == "" {
		return models.DataScopeAll
	}
	return scope
}
