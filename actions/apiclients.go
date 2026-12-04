package actions

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"

	"app/internal/apiscope"
	"app/internal/softdelete"
	"app/models"
)

// IssueAPIClient creates a third-party client key; plain key returned once.
// Pass userID=nil for a tenant service account.
func IssueAPIClient(ctx context.Context, userID *int64, name, scopes string) (plain string, client models.APIClient, err error) {
	scopes = apiscope.Normalize(scopes)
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

// FindAPIClientActor resolves a client key. User may be nil for service accounts.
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
	now := date.Now(ctx)
	_ = model.Update(ctx, &client, db.Values{"last_used_at": now})

	if client.UserID == nil {
		return &client, nil, nil
	}
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Find(ctx, *client.UserID)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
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

// RotateAPIClientKey replaces the client key hash and returns the new plain key once.
func RotateAPIClientKey(ctx context.Context, id int64) (plain string, client models.APIClient, err error) {
	client, err = model.Query[models.APIClient]().Find(ctx, id)
	if err != nil {
		return "", models.APIClient{}, err
	}
	plain = "ck_" + str.Random(40)
	if err := model.Update(ctx, &client, db.Values{"key_hash": HashToken(plain)}); err != nil {
		return "", models.APIClient{}, err
	}
	client.KeyHash = HashToken(plain)
	return plain, client, nil
}
