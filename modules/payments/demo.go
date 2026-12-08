package payments

import (
	"context"
	"os"
	"strings"

	"go.laravel.com/model"
)

// SeedDemo fills one Ocean credential and VND collect/payout products when
// the tables are empty. Credentials prefer OCEAN_* env; otherwise placeholders.
func SeedDemo(ctx context.Context) error {
	exists, err := model.Query[Credential]().Exists(ctx)
	if err != nil || exists {
		return err
	}

	cfg := CredentialConfig{
		"merchant_sn": strings.TrimSpace(os.Getenv("OCEAN_MERCHANT_SN")),
		"api_secret":  strings.TrimSpace(os.Getenv("OCEAN_API_SECRET")),
		"gateway":     strings.TrimRight(strings.TrimSpace(os.Getenv("OCEAN_GATEWAY")), "/"),
	}
	if cfg["merchant_sn"] == "" {
		cfg["merchant_sn"] = "DEMO_MERCHANT"
	}
	if cfg["api_secret"] == "" {
		cfg["api_secret"] = "demo-secret-change-me"
	}
	if cfg["gateway"] == "" {
		cfg["gateway"] = "https://ocean.example.com"
	}
	sealed, err := SealConfig(ctx, cfg)
	if err != nil {
		return err
	}

	cred := Credential{
		Name:     "Ocean VN (demo)",
		Provider: "ocean",
		Currency: "VND",
		Config:   sealed,
		Status:   CredentialActive,
	}
	if err := model.Create(ctx, &cred); err != nil {
		return err
	}

	collect := Product{
		Name: "VN QR collect", Provider: "ocean", CredentialID: cred.ID,
		Direction: DirectionCollect, Currency: "VND", PayMethod: "QR",
		ScopeUse: ScopeCollect, AmountScale: 10000, Status: ProductActive,
	}
	if err := model.Create(ctx, &collect); err != nil {
		return err
	}
	payout := Product{
		Name: "VN bank payout", Provider: "ocean", CredentialID: cred.ID,
		Direction: DirectionPayout, Currency: "VND", AccountType: "PERSONAL_BANK_ACCOUNT",
		ScopeUse: ScopeCollect, AmountScale: 10000, RequiresBank: true, Status: ProductActive,
	}
	if err := model.Create(ctx, &payout); err != nil {
		return err
	}

	if err := model.Create(ctx, &CollectMethod{
		Source: CollectSourceLocal, SourceID: collect.ID,
		Name: "Top up (VND QR)", Enabled: true, SortOrder: 10,
	}); err != nil {
		return err
	}
	return model.Create(ctx, &CollectMethod{
		Source: CollectSourceLocal, SourceID: payout.ID,
		Name: "Withdraw (VND)", Enabled: false, SortOrder: 20,
	})
}
