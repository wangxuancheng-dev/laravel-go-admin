package payments

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/tenancy"
)

func CollectMethodIndex(r *web.Request) *web.Response {
	local, err := model.Query[Product]().Where("status", "=", ProductActive).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	methods, err := model.Query[CollectMethod]().OrderBy("sort_order").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	byKey := map[string]CollectMethod{}
	for _, m := range methods {
		byKey[m.Source+":"+itoa64(m.SourceID)] = m
	}

	type item struct {
		Source    string `json:"source"`
		SourceID  int64  `json:"source_id"`
		Name      string `json:"name"`
		Direction string `json:"direction"`
		Currency  string `json:"currency"`
		Provider  string `json:"provider"`
		Enabled   bool   `json:"enabled"`
	}
	items := make([]item, 0)

	for _, p := range local {
		if p.ScopeUse == ScopeBilling {
			continue
		}
		row, ok := byKey[CollectSourceLocal+":"+itoa64(p.ID)]
		name := p.Name
		enabled := false
		if ok {
			enabled = row.Enabled
			if row.Name != "" {
				name = row.Name
			}
		}
		items = append(items, item{
			Source: CollectSourceLocal, SourceID: p.ID, Name: name,
			Direction: p.Direction, Currency: p.Currency, Provider: p.Provider, Enabled: enabled,
		})
	}

	if tenancy.Enabled(r) && tenancy.From(r).Tenant != nil {
		platform := tenancy.Platform(r)
		tenant := tenancy.From(r).Tenant
		grants, err := model.Query[TenantProductGrant]().
			Where("tenant_id", "=", tenant.ID).
			Where("enabled", "=", true).
			Get(platform)
		if err != nil {
			return web.Fail(err)
		}
		for _, g := range grants {
			p, err := model.Find[Product](platform, g.PaymentProductID)
			if err != nil {
				if db.IsNotFound(err) {
					continue
				}
				return web.Fail(err)
			}
			if p.Status != ProductActive || p.ScopeUse == ScopeBilling {
				continue
			}
			row, ok := byKey[CollectSourcePlatform+":"+itoa64(p.ID)]
			name := p.Name
			enabled := false
			if ok {
				enabled = row.Enabled
				if row.Name != "" {
					name = row.Name
				}
			}
			items = append(items, item{
				Source: CollectSourcePlatform, SourceID: p.ID, Name: name,
				Direction: p.Direction, Currency: p.Currency, Provider: p.Provider, Enabled: enabled,
			})
		}
	}

	return inertia.Render("admin/payments/CollectMethods", inertia.Props{"methods": items})
}

type collectMethodUpdateForm struct {
	Items []struct {
		Source   string `json:"source"`
		SourceID int64  `json:"source_id"`
		Name     string `json:"name"`
		Enabled  bool   `json:"enabled"`
	} `json:"items"`
}

func (f *collectMethodUpdateForm) Rules() validation.Rules {
	return validation.For(f)
}

func CollectMethodUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[collectMethodUpdateForm]()
	if err != nil {
		return web.Fail(err)
	}
	for _, item := range form.Items {
		if item.Source != CollectSourceLocal && item.Source != CollectSourcePlatform {
			continue
		}
		existing, err := model.Query[CollectMethod]().
			Where("source", "=", item.Source).
			Where("source_id", "=", item.SourceID).
			First(r)
		if err != nil && !db.IsNotFound(err) {
			return web.Fail(err)
		}
		if db.IsNotFound(err) {
			m := CollectMethod{Source: item.Source, SourceID: item.SourceID, Name: item.Name, Enabled: item.Enabled}
			if err := model.Create(r, &m); err != nil {
				return web.Fail(err)
			}
			continue
		}
		if err := model.Update(r, &existing, db.Values{"name": item.Name, "enabled": item.Enabled}); err != nil {
			return web.Fail(err)
		}
	}
	i18n.Flash(r, "status", "payments.collect_updated")
	return web.Redirect(tenancyPath(r, "/payments/collect-methods"))
}

func itoa64(id int64) string {
	return formatInt64(id)
}
