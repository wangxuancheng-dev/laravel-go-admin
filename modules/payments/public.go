package payments

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/module"
	"app/internal/tenancy"
)

type methodDTO struct {
	Source       string `json:"source"`
	SourceID     int64  `json:"source_id"`
	Name         string `json:"name"`
	Direction    string `json:"direction"`
	Currency     string `json:"currency"`
	MinAmount    int64  `json:"min_amount"`
	MaxAmount    int64  `json:"max_amount"`
	Provider     string `json:"provider"`
	RequiresBank bool   `json:"requires_bank"`
}

func PublicPayShow(r *web.Request) *web.Response {
	// /pay is collect-scope only; payout stays on the public API.
	methods, err := listEnabledMethods(r, DirectionCollect)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("public/Pay", inertia.Props{
		"methods": methods,
		"banks":   Banks(),
	})
}

func PublicMethodIndex(r *web.Request) *web.Response {
	// Public methods are collect-only; payout is admin/wallet, not /pay.
	methods, err := listEnabledMethods(r, DirectionCollect)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"methods": methods})
}

type publicCollectForm struct {
	Source          string            `json:"source"`
	SourceID        int64             `json:"source_id"`
	Amount          int64             `json:"amount"`
	UserID          string            `json:"user_id"`
	UnifiedBankCode string            `json:"unified_bank_code"`
	Metadata        map[string]string `json:"metadata"`
}

func (f *publicCollectForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Source, rule.Required, rule.In(CollectSourceLocal, CollectSourcePlatform)),
		rule.Field(&f.SourceID, rule.Required),
		rule.Field(&f.Amount, rule.Required, rule.Min(1)),
		rule.Field(&f.Metadata, rule.Max(20)),
	)
}

func PublicCollectStore(r *web.Request) *web.Response {
	form, err := r.Validate[publicCollectForm]()
	if err != nil {
		return web.Fail(err)
	}
	method, err := ResolveCollect(r, form.Source, form.SourceID)
	if err != nil {
		return web.Fail(err)
	}
	if err := AssertMajorInRange(method.Product, form.Amount); err != nil {
		return i18n.Fail(r, err)
	}
	params := map[string]string{"user_id": form.UserID}
	banks, err := resolveBankParams(method.Product, form.UnifiedBankCode)
	if err != nil {
		return web.Fail(err)
	}
	for k, v := range banks {
		params[k] = v
	}
	meta := ClientMetadata(form.Metadata)
	idem := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idem == "" {
		idem = uuid.NewString()
	}
	_, result, err := method.Collect(r, CreateInput{
		Source:         "collect",
		SourceID:       form.UserID,
		Amount:         form.Amount,
		IdempotencyKey: "collect:" + idem,
		Metadata:       meta,
		Params:         params,
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{
		"kind": result.Kind, "url": result.URL, "qrcode": result.QRCode, "params": result.Params,
		"metadata": meta,
	})
}

func listEnabledMethods(r *web.Request, direction string) ([]methodDTO, error) {
	methods, err := model.Query[CollectMethod]().Where("enabled", "=", true).OrderBy("sort_order").OrderBy("id").Get(r)
	if err != nil {
		return nil, err
	}
	out := make([]methodDTO, 0, len(methods))
	for _, m := range methods {
		product, ok, err := resolveCollectProductMeta(r, m)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if direction != "" && product.Direction != direction {
			continue
		}
		name := product.Name
		if m.Name != "" {
			name = m.Name
		}
		out = append(out, methodDTO{
			Source: m.Source, SourceID: m.SourceID, Name: name,
			Direction: product.Direction, Currency: product.Currency, Provider: product.Provider,
			MinAmount: product.MinAmount, MaxAmount: product.MaxAmount,
			RequiresBank: ProductNeedsBank(product),
		})
	}
	return out, nil
}

func resolveCollectProductMeta(r *web.Request, m CollectMethod) (Product, bool, error) {
	product, _, err := loadCollectProduct(r, m.Source, m.SourceID)
	if err != nil {
		if db.IsNotFound(err) {
			return Product{}, false, nil
		}
		return Product{}, false, err
	}
	if product.Status != ProductActive {
		return Product{}, false, nil
	}
	return product, true, nil
}

func resolveEnabledCollect(r context.Context, source string, sourceID int64, wantDir string) (Product, CredentialConfig, error) {
	method, err := model.Query[CollectMethod]().
		Where("source", "=", source).
		Where("source_id", "=", sourceID).
		Where("enabled", "=", true).
		First(r)
	if err != nil {
		if db.IsNotFound(err) {
			return Product{}, nil, fmt.Errorf("payments: method not enabled")
		}
		return Product{}, nil, err
	}
	product, cfg, err := loadCollectProduct(r, method.Source, method.SourceID)
	if err != nil {
		return Product{}, nil, err
	}
	if product.Status != ProductActive {
		return Product{}, nil, fmt.Errorf("payments: product disabled")
	}
	if product.ScopeUse == ScopeBilling {
		return Product{}, nil, fmt.Errorf("payments: product not available for collect")
	}
	if wantDir == DirectionCollect && product.Direction == DirectionPayout {
		return Product{}, nil, fmt.Errorf("payments: product is payout-only")
	}
	if wantDir == DirectionPayout && product.Direction == DirectionCollect {
		return Product{}, nil, fmt.Errorf("payments: product is collect-only")
	}
	return product, cfg, nil
}

func loadCollectProduct(r context.Context, source string, sourceID int64) (Product, CredentialConfig, error) {
	switch source {
	case CollectSourceLocal:
		product, _, cfg, err := LoadProduct(r, sourceID)
		return product, cfg, err
	case CollectSourcePlatform:
		if !tenancy.Enabled(r) || tenancy.From(r).Tenant == nil {
			return Product{}, nil, fmt.Errorf("payments: platform product requires tenant")
		}
		tenant := tenancy.From(r).Tenant
		platform := tenancy.Platform(r)
		granted, err := PlatformProductGranted(platform, tenant.ID, sourceID)
		if err != nil {
			return Product{}, nil, err
		}
		if !granted {
			return Product{}, nil, fmt.Errorf("payments: platform product not granted")
		}
		product, _, cfg, err := LoadProduct(platform, sourceID)
		return product, cfg, err
	default:
		return Product{}, nil, fmt.Errorf("payments: unknown collect source %q", source)
	}
}

func collectWithLoaded(ctx context.Context, productSource string, product Product, cfg CredentialConfig, in CreateInput) (Payment, module.PaymentCheckoutResult, error) {
	in.Provider = product.Provider
	in.Currency = product.Currency
	in.AmountScale = product.AmountScale
	if in.Amount > 0 && product.AmountScale > 1 {
		in.Amount = ScaleAmount(in.Amount, product.AmountScale)
	}
	params := MergeParams(
		DecodeParams(product.Params),
		map[string]string{"pay_method": product.PayMethod},
		in.Params,
	)
	in.Params = ProviderParams(product.Provider, cfg, params)
	in.Metadata = attachProductMeta(in.Metadata, product.ID, productSource)
	return Create(ctx, in)
}

// attachProductMeta copies caller metadata then sets product binding keys so
// the caller's echo map is never mutated.
func attachProductMeta(in map[string]string, productID int64, productSource string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		out[k] = v
	}
	out["product_id"] = formatInt64(productID)
	out["product_source"] = productSource
	return out
}
