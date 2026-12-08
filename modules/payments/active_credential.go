package payments

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// ActiveProviderParams returns MapCredential params for the first active
// credential of provider on ctx's database, or nil when none exist.
func ActiveProviderParams(ctx context.Context, provider string) (map[string]string, error) {
	row, err := model.Query[Credential]().
		Where("provider", "=", provider).
		Where("status", "=", CredentialActive).
		OrderBy("id").
		First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	cfg, err := OpenConfig(ctx, row.Config)
	if err != nil {
		return nil, err
	}
	return ProviderParams(provider, cfg, nil), nil
}

// ActiveCredentialParamsList opens every active credential for provider
// (oldest first). Used when verifying webhooks against rotated secrets.
func ActiveCredentialParamsList(ctx context.Context, provider string) ([]map[string]string, error) {
	rows, err := model.Query[Credential]().
		Where("provider", "=", provider).
		Where("status", "=", CredentialActive).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]string, 0, len(rows))
	for _, row := range rows {
		cfg, err := OpenConfig(ctx, row.Config)
		if err != nil {
			return nil, err
		}
		out = append(out, ProviderParams(provider, cfg, nil))
	}
	return out, nil
}
