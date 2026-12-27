package payments

import (
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
)

func TenantGrantIndex(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	products, err := model.Query[Product]().Where("status", "=", ProductActive).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	grants, err := model.Query[TenantProductGrant]().Where("tenant_id", "=", tenant.ID).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	enabled := map[int64]bool{}
	for _, g := range grants {
		enabled[g.PaymentProductID] = g.Enabled
	}
	type row struct {
		ID        int64  `json:"id"`
		Name      string `json:"name"`
		Provider  string `json:"provider"`
		Direction string `json:"direction"`
		Currency  string `json:"currency"`
		Granted   bool   `json:"granted"`
	}
	out := make([]row, 0, len(products))
	for _, p := range products {
		out = append(out, row{
			ID: p.ID, Name: p.Name, Provider: p.Provider, Direction: p.Direction,
			Currency: p.Currency, Granted: enabled[p.ID],
		})
	}
	return inertia.Render("platform/payments/TenantGrants", inertia.Props{
		"tenant":   map[string]any{"id": tenant.ID, "code": tenant.Code, "name": tenant.Name},
		"products": out,
	})
}

type grantForm struct {
	ProductIDs []int64 `json:"product_ids"`
}

func (f *grantForm) Rules() validation.Rules {
	return validation.For(f)
}

func TenantGrantUpdate(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[grantForm]()
	if err != nil {
		return web.Fail(err)
	}
	// A product deleted since the page was opened is left out.
	products, err := model.Query[Product]().WhereIn("id", form.ProductIDs).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	want := map[int64]bool{}
	for _, p := range products {
		want[p.ID] = true
	}
	existing, err := model.Query[TenantProductGrant]().Where("tenant_id", "=", tenant.ID).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	have := map[int64]TenantProductGrant{}
	for _, g := range existing {
		have[g.PaymentProductID] = g
	}
	for id, g := range have {
		if !want[id] {
			if err := model.Delete(r, &g); err != nil {
				return web.Fail(err)
			}
		} else if !g.Enabled {
			if err := model.Update(r, &g, db.Values{"enabled": true}); err != nil {
				return web.Fail(err)
			}
		}
		delete(want, id)
	}
	for id := range want {
		g := TenantProductGrant{TenantID: tenant.ID, PaymentProductID: id, Enabled: true}
		if err := model.Create(r, &g); err != nil {
			return web.Fail(err)
		}
	}
	i18n.Flash(r, "status", "Tenant payment products updated.")
	return web.Redirect(tenancy.Path(r, "/payments/tenants/"+strconv.FormatInt(tenant.ID, 10)+"/products"))
}
