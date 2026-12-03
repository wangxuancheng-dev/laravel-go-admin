package actions

import (
	"context"

	"go.laravel.com/model"
	"go.laravel.com/str"

	"app/models"
)

func CreateWebhook(ctx context.Context, url, events string) (models.WebhookEndpoint, string, error) {
	if events == "" {
		events = "*"
	}
	secret := "whsec_" + str.Random(32)
	endpoint := models.WebhookEndpoint{
		URL:    url,
		Secret: secret,
		Events: events,
		Active: true,
	}
	if err := model.Create(ctx, &endpoint); err != nil {
		return models.WebhookEndpoint{}, "", err
	}
	return endpoint, secret, nil
}

func ListWebhooks(ctx context.Context) ([]models.WebhookEndpoint, error) {
	return model.Query[models.WebhookEndpoint]().OrderByDesc("id").Get(ctx)
}

func DeleteWebhook(ctx context.Context, id int64) error {
	endpoint, err := model.Query[models.WebhookEndpoint]().Find(ctx, id)
	if err != nil {
		return err
	}
	return model.Delete(ctx, &endpoint)
}
