package payments

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
)

type methodDTO struct {
	Source       string `json:"source"`
	SourceID     int64  `json:"source_id"`
	Name         string `json:"name"`
	Direction    string `json:"direction"`
	Currency     string `json:"currency"`
	Provider     string `json:"provider"`
	RequiresBank bool   `json:"requires_bank"`
}

func PublicPayShow(r *web.Request) *web.Response {
	methods, err := listEnabledMethods(r, "")
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("public/Pay", inertia.Props{
		"methods": methods,
		"banks":   Banks(),
	})
}

func PublicMethodIndex(r *web.Request) *web.Response {
	direction := r.URL.Query().Get("direction")
	methods, err := listEnabledMethods(r, direction)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"methods": methods})
}

type publicCollectForm struct {
	Source   string `json:"source"`
	SourceID int64  `json:"source_id"`
	Amount   int64  `json:"amount"`
	UserID   string `json:"user_id"`
}

func (f *publicCollectForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Source, rule.Required, rule.In(OfferingSourceLocal, OfferingSourcePlatform)),
		rule.Field(&f.SourceID, rule.Required),
		rule.Field(&f.Amount, rule.Required, rule.Min(1)),
	)
}

func PublicCollectStore(r *web.Request) *web.Response {
	form, err := r.Validate[publicCollectForm]()
	if err != nil {
		return web.Fail(err)
	}
	product, cfg, err := resolveEnabledOffering(r, form.Source, form.SourceID, DirectionCollect)
	if err != nil {
		return web.Fail(err)
	}
	callback := NotifyURL(r.Root(), product.Provider)
	_, result, err := collectWithLoaded(r, form.Source, product, cfg, CreateInput{
		Source:         "storefront",
		SourceID:       form.UserID,
		Amount:         form.Amount,
		IdempotencyKey: "storefront-collect:" + uuid.NewString(),
		Params: map[string]string{
			"callback_url": callback,
			"return_url":   r.Root() + tenancy.Path(r, "/pay"),
			"user_id":      form.UserID,
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{
		"kind": result.Kind, "url": result.URL, "qrcode": result.QRCode, "params": result.Params,
	})
}

type publicPayoutForm struct {
	Source          string `json:"source"`
	SourceID        int64  `json:"source_id"`
	Amount          int64  `json:"amount"`
	UnifiedBankCode string `json:"unified_bank_code"`
	AccountNo       string `json:"account_no"`
	AccountName     string `json:"account_name"`
	AccountType     string `json:"account_type"`
	UserID          string `json:"user_id"`
}

func (f *publicPayoutForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Source, rule.Required, rule.In(OfferingSourceLocal, OfferingSourcePlatform)),
		rule.Field(&f.SourceID, rule.Required),
		rule.Field(&f.Amount, rule.Required, rule.Min(1)),
		rule.Field(&f.AccountNo, rule.Required),
		rule.Field(&f.AccountName, rule.Required),
	)
}

func PublicPayoutStore(r *web.Request) *web.Response {
	form, err := r.Validate[publicPayoutForm]()
	if err != nil {
		return web.Fail(err)
	}
	product, cfg, err := resolveEnabledOffering(r, form.Source, form.SourceID, DirectionPayout)
	if err != nil {
		return web.Fail(err)
	}
	if ProductNeedsBank(product) {
		if form.UnifiedBankCode == "" {
			return web.Fail(fmt.Errorf("payments: bank code required"))
		}
		if _, ok := BankByCode(form.UnifiedBankCode); !ok {
			return web.Fail(fmt.Errorf("payments: unknown bank %q", form.UnifiedBankCode))
		}
	}
	callback := PayoutNotifyURL(r.Root(), product.Provider)
	accountType := form.AccountType
	if accountType == "" {
		accountType = product.AccountType
	}
	if accountType == "" {
		accountType = "PERSONAL_BANK_ACCOUNT"
	}
	payout, _, err := payoutWithLoaded(r, form.Source, product, cfg, PayoutInput{
		Source:         "storefront",
		SourceID:       form.UserID,
		Amount:         form.Amount,
		IdempotencyKey: "storefront-payout:" + uuid.NewString(),
		CallbackURL:    callback,
		Params: map[string]string{
			"unified_bank_code": form.UnifiedBankCode,
			"account_no":        form.AccountNo,
			"account_name":      form.AccountName,
			"account_type":      accountType,
			"user_id":           form.UserID,
		},
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"id": payout.ID, "status": payout.Status})
}

func listEnabledMethods(r *web.Request, direction string) ([]methodDTO, error) {
	offerings, err := model.Query[Offering]().Where("enabled", "=", true).OrderBy("sort_order").OrderBy("id").Get(r)
	if err != nil {
		return nil, err
	}
	out := make([]methodDTO, 0, len(offerings))
	for _, o := range offerings {
		product, ok, err := resolveOfferingProductMeta(r, o)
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
		if o.Name != "" {
			name = o.Name
		}
		out = append(out, methodDTO{
			Source: o.Source, SourceID: o.SourceID, Name: name,
			Direction: product.Direction, Currency: product.Currency, Provider: product.Provider,
			RequiresBank: ProductNeedsBank(product),
		})
	}
	return out, nil
}

func resolveOfferingProductMeta(r *web.Request, o Offering) (Product, bool, error) {
	product, _, err := loadOfferingProduct(r, o.Source, o.SourceID)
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

func resolveEnabledOffering(r *web.Request, source string, sourceID int64, wantDir string) (Product, CredentialConfig, error) {
	offering, err := model.Query[Offering]().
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
	product, cfg, err := loadOfferingProduct(r, offering.Source, offering.SourceID)
	if err != nil {
		return Product{}, nil, err
	}
	if product.Status != ProductActive {
		return Product{}, nil, fmt.Errorf("payments: product disabled")
	}
	if product.ScopeUse == ScopeBilling {
		return Product{}, nil, fmt.Errorf("payments: product not available on storefront")
	}
	if wantDir == DirectionCollect && product.Direction == DirectionPayout {
		return Product{}, nil, fmt.Errorf("payments: product is payout-only")
	}
	if wantDir == DirectionPayout && product.Direction == DirectionCollect {
		return Product{}, nil, fmt.Errorf("payments: product is collect-only")
	}
	return product, cfg, nil
}

func loadOfferingProduct(r *web.Request, source string, sourceID int64) (Product, CredentialConfig, error) {
	switch source {
	case OfferingSourceLocal:
		product, _, cfg, err := LoadProduct(r, sourceID)
		return product, cfg, err
	case OfferingSourcePlatform:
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
		return Product{}, nil, fmt.Errorf("payments: unknown offering source %q", source)
	}
}

func collectWithLoaded(ctx context.Context, productSource string, product Product, cfg CredentialConfig, in CreateInput) (Payment, module.PaymentCheckoutResult, error) {
	in.Provider = product.Provider
	in.Currency = product.Currency
	if in.Amount > 0 && product.AmountScale > 1 {
		in.Amount = ScaleAmount(in.Amount, product.AmountScale)
	}
	params := MergeParams(
		DecodeParams(product.Params),
		map[string]string{"pay_method": product.PayMethod},
		in.Params,
	)
	in.Params = ProviderParams(product.Provider, cfg, params)
	if in.Metadata == nil {
		in.Metadata = map[string]string{}
	}
	in.Metadata["product_id"] = formatInt64(product.ID)
	in.Metadata["product_source"] = productSource
	return Create(ctx, in)
}

func payoutWithLoaded(ctx context.Context, productSource string, product Product, cfg CredentialConfig, in PayoutInput) (Payout, module.PaymentPayoutResult, error) {
	in.Provider = product.Provider
	in.Currency = product.Currency
	if in.Amount > 0 && product.AmountScale > 1 {
		in.Amount = ScaleAmount(in.Amount, product.AmountScale)
	}
	params := MergeParams(
		DecodeParams(product.Params),
		map[string]string{"account_type": product.AccountType},
		in.Params,
	)
	in.Params = ProviderParams(product.Provider, cfg, params)
	if in.Metadata == nil {
		in.Metadata = map[string]string{}
	}
	in.Metadata["product_id"] = formatInt64(product.ID)
	in.Metadata["product_source"] = productSource
	return CreatePayout(ctx, in)
}
