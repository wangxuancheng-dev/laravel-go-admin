package actions

import (
	"context"
	"errors"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/models"
)

var ErrAddonInUse = errors.New("tenants have this add-on")

// AddonInput is what the platform sets on an add-on.
type AddonInput struct {
	Slug        string
	Name        string
	StripePrice string
	Description string
	Sort        int
	Enabled     bool
}

func CreateAddon(ctx context.Context, in AddonInput) (models.PlanAddon, error) {
	addon := models.PlanAddon{
		Slug: in.Slug, Name: in.Name, StripePrice: in.StripePrice,
		Description: in.Description, Sort: in.Sort, Enabled: in.Enabled,
	}
	if err := model.Create(tenancy.Platform(ctx), &addon); err != nil {
		return models.PlanAddon{}, err
	}
	return addon, nil
}

// UpdateAddon changes how an add-on is named, priced and ordered; its slug stays.
func UpdateAddon(ctx context.Context, addon *models.PlanAddon, in AddonInput) error {
	return model.Update(tenancy.Platform(ctx), addon, db.Values{
		"name": in.Name, "stripe_price": in.StripePrice, "description": in.Description,
		"sort": in.Sort, "enabled": in.Enabled,
	})
}

// DeleteAddon removes an add-on no subscription carries.
func DeleteAddon(ctx context.Context, addon models.PlanAddon) error {
	return db.Transaction(tenancy.Platform(ctx), func(tx context.Context) error {
		used, err := model.Query[models.TenantAddon]().
			Where("addon_id", "=", addon.ID).Where("active", "=", true).Exists(tx)
		if err != nil {
			return err
		}
		if used {
			return ErrAddonInUse
		}
		if _, err := model.Query[models.TenantAddon]().Where("addon_id", "=", addon.ID).Delete(tx); err != nil {
			return err
		}
		_, err = model.Query[models.PlanAddon]().Where("id", "=", addon.ID).Delete(tx)
		return err
	})
}

// AddonsForPrices returns the add-ons billed at any of the Stripe prices.
func AddonsForPrices(ctx context.Context, prices []string) ([]models.PlanAddon, error) {
	if len(prices) == 0 {
		return nil, nil
	}
	return model.Query[models.PlanAddon]().
		WhereIn("stripe_price", prices).OrderBy("sort").OrderBy("id").Get(tenancy.Platform(ctx))
}

// SyncTenantAddons makes exactly the given add-ons active on the tenant and
// marks every other one it has had inactive.
func SyncTenantAddons(ctx context.Context, tenant models.Tenant, addonIDs []int64) error {
	return db.Transaction(tenancy.Platform(ctx), func(tx context.Context) error {
		have, err := model.Query[models.TenantAddon]().Where("tenant_id", "=", tenant.ID).Get(tx)
		if err != nil {
			return err
		}
		for _, row := range have {
			active := slices.Contains(addonIDs, row.AddonID)
			if row.Active == active {
				continue
			}
			if err := model.Update(tx, &row, db.Values{"active": active}); err != nil {
				return err
			}
		}
		for _, id := range addonIDs {
			if slices.ContainsFunc(have, func(row models.TenantAddon) bool { return row.AddonID == id }) {
				continue
			}
			row := models.TenantAddon{TenantID: tenant.ID, AddonID: id, Active: true}
			if err := model.Create(tx, &row); err != nil {
				return err
			}
		}
		return nil
	})
}

// ActiveAddonIDs lists the add-ons the tenant's subscription carries.
func ActiveAddonIDs(ctx context.Context, tenant models.Tenant) ([]int64, error) {
	return model.Query[models.TenantAddon]().
		Where("tenant_id", "=", tenant.ID).Where("active", "=", true).
		Pluck[int64](tenancy.Platform(ctx), "addon_id")
}
