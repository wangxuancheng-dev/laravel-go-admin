package actions

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"

	"app/models"
)

// IssueAPIClient creates a third-party client key; plain key returned once.
func IssueAPIClient(ctx context.Context, name, scopes string) (plain string, client models.APIClient, err error) {
	if scopes == "" {
		scopes = "*"
	}
	plain = "ck_" + str.Random(40)
	client = models.APIClient{
		Name:    name,
		KeyHash: HashToken(plain),
		Scopes:  scopes,
	}
	if err := model.Create(ctx, &client); err != nil {
		return "", models.APIClient{}, err
	}
	return plain, client, nil
}

// FindAPIClientByPlain resolves an X-API-Key / Bearer client credential.
func FindAPIClientByPlain(ctx context.Context, plain string) (*models.APIClient, error) {
	if plain == "" {
		return nil, nil
	}
	client, err := model.Query[models.APIClient]().Where("key_hash", "=", HashToken(plain)).First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	now := date.Now(ctx)
	_ = model.Update(ctx, &client, db.Values{"last_used_at": now})
	return &client, nil
}

func ListAPIClients(ctx context.Context) ([]models.APIClient, error) {
	return model.Query[models.APIClient]().OrderByDesc("id").Get(ctx)
}
