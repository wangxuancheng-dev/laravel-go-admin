package payments

import (
	"context"

	"go.laravel.com/model"
)

// SeedDemo fills one Alipay credential and a CNY collect product when the
// tables are empty. Placeholders must be replaced in Payments → Credentials.
func SeedDemo(ctx context.Context) error {
	exists, err := model.Query[Credential]().Exists(ctx)
	if err != nil || exists {
		return err
	}

	sealed, err := SealConfig(ctx, CredentialConfig{
		"app_id":              "DEMO_APP",
		"private_key":         "demo-key-change-me",
		"platform_public_key": "demo-key-change-me",
	})
	if err != nil {
		return err
	}

	cred := Credential{
		Name:     "Alipay (demo)",
		Provider: "alipay",
		Currency: "CNY",
		Config:   sealed,
		Status:   CredentialActive,
	}
	if err := model.Create(ctx, &cred); err != nil {
		return err
	}

	collect := Product{
		Name: "Alipay QR collect", Provider: "alipay", CredentialID: cred.ID,
		Direction: DirectionCollect, Currency: "CNY", PayMethod: "qr",
		ScopeUse: ScopeCollect, AmountScale: 100, Status: ProductActive,
	}
	if err := model.Create(ctx, &collect); err != nil {
		return err
	}
	return model.Create(ctx, &CollectMethod{
		Source: CollectSourceLocal, SourceID: collect.ID,
		Name: "Top up (Alipay)", Enabled: true, SortOrder: 10,
	})
}
