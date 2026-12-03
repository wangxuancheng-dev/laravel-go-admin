package actions

import (
	"context"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"

	"app/models"
)

// IssueAPIClient creates a third-party client key bound to userID; plain key returned once.
func IssueAPIClient(ctx context.Context, userID int64, name, scopes string) (plain string, client models.APIClient, err error) {
	scopes = normalizeScopes(scopes)
	plain = "ck_" + str.Random(40)
	client = models.APIClient{
		UserID:  userID,
		Name:    name,
		KeyHash: HashToken(plain),
		Scopes:  scopes,
	}
	if err := model.Create(ctx, &client); err != nil {
		return "", models.APIClient{}, err
	}
	return plain, client, nil
}

// FindAPIClientActor resolves a client key to its owning user.
func FindAPIClientActor(ctx context.Context, plain string) (*models.APIClient, *models.User, error) {
	if plain == "" {
		return nil, nil, nil
	}
	client, err := model.Query[models.APIClient]().Where("key_hash", "=", HashToken(plain)).First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	user, err := model.Query[models.User]().Find(ctx, client.UserID)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	now := date.Now(ctx)
	_ = model.Update(ctx, &client, db.Values{"last_used_at": now})
	return &client, &user, nil
}

func ListAPIClients(ctx context.Context) ([]models.APIClient, error) {
	return model.Query[models.APIClient]().OrderByDesc("id").Get(ctx)
}

func RevokeAPIClient(ctx context.Context, id int64) error {
	client, err := model.Query[models.APIClient]().Find(ctx, id)
	if err != nil {
		return err
	}
	return model.Delete(ctx, &client)
}

func normalizeScopes(scopes string) string {
	var parts []string
	for _, part := range strings.Split(scopes, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return "*"
	}
	return strings.Join(parts, ",")
}
