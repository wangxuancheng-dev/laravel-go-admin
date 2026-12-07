package payments

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/internal/tenancy"
)

func OfferingIndex(r *web.Request) *web.Response {
	local, err := model.Query[Product]().Where("status", "=", ProductActive).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	offerings, err := model.Query[Offering]().OrderBy("sort_order").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	byKey := map[string]Offering{}
	for _, o := range offerings {
		byKey[o.Source+":"+itoa64(o.SourceID)] = o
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
		o, ok := byKey[OfferingSourceLocal+":"+itoa64(p.ID)]
		name := p.Name
		enabled := false
		if ok {
			enabled = o.Enabled
			if o.Name != "" {
				name = o.Name
			}
		}
		items = append(items, item{
			Source: OfferingSourceLocal, SourceID: p.ID, Name: name,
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
			o, ok := byKey[OfferingSourcePlatform+":"+itoa64(p.ID)]
			name := p.Name
			enabled := false
			if ok {
				enabled = o.Enabled
				if o.Name != "" {
					name = o.Name
				}
			}
			items = append(items, item{
				Source: OfferingSourcePlatform, SourceID: p.ID, Name: name,
				Direction: p.Direction, Currency: p.Currency, Provider: p.Provider, Enabled: enabled,
			})
		}
	}

	return inertia.Render("admin/payments/Offerings", inertia.Props{"offerings": items})
}

type offeringUpdateForm struct {
	Items []struct {
		Source   string `json:"source"`
		SourceID int64  `json:"source_id"`
		Name     string `json:"name"`
		Enabled  bool   `json:"enabled"`
	} `json:"items"`
}

func (f *offeringUpdateForm) Rules() validation.Rules {
	return validation.For(f)
}

func OfferingUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[offeringUpdateForm]()
	if err != nil {
		return web.Fail(err)
	}
	for _, item := range form.Items {
		if item.Source != OfferingSourceLocal && item.Source != OfferingSourcePlatform {
			continue
		}
		existing, err := model.Query[Offering]().
			Where("source", "=", item.Source).
			Where("source_id", "=", item.SourceID).
			First(r)
		if err != nil && !db.IsNotFound(err) {
			return web.Fail(err)
		}
		if db.IsNotFound(err) {
			o := Offering{Source: item.Source, SourceID: item.SourceID, Name: item.Name, Enabled: item.Enabled}
			if err := model.Create(r, &o); err != nil {
				return web.Fail(err)
			}
			continue
		}
		if err := model.Update(r, &existing, db.Values{"name": item.Name, "enabled": item.Enabled}); err != nil {
			return web.Fail(err)
		}
	}
	inertia.Flash(r, "status", "C-end payment methods updated.")
	return web.Redirect(tenancyPath(r, "/payments/offerings"))
}

func itoa64(id int64) string {
	return formatInt64(id)
}
