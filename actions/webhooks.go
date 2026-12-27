package actions

import (
	"context"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"

	"app/internal/safeurl"
	"app/models"
)

func CreateWebhook(ctx context.Context, rawURL, events string) (models.WebhookEndpoint, string, error) {
	if err := safeurl.CheckHTTP(rawURL); err != nil {
		return models.WebhookEndpoint{}, "", err
	}
	if events == "" {
		events = "*"
	}
	secret := "whsec_" + str.Random(32)
	endpoint := models.WebhookEndpoint{
		URL:    rawURL,
		Secret: crypt.NewEncrypted(secret),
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

func ListWebhookDeliveries(ctx context.Context, limit int) ([]models.WebhookDelivery, error) {
	return ListWebhookDeliveriesFiltered(ctx, "", limit)
}

func ListWebhookDeliveriesFiltered(ctx context.Context, status string, limit int) ([]models.WebhookDelivery, error) {
	if limit <= 0 {
		limit = 50
	}
	q := model.Query[models.WebhookDelivery]().With("endpoint").OrderByDesc("id")
	if status != "" {
		q = q.Where("status", "=", status)
	}
	return q.Limit(limit).Get(ctx)
}

func WebhookDeliveriesQuery(status string) *model.Builder[models.WebhookDelivery] {
	q := model.Query[models.WebhookDelivery]().With("endpoint").OrderByDesc("id")
	if status != "" {
		q = q.Where("status", "=", status)
	}
	return q
}

// keepWebhookDeliveries is how long the delivery log keeps each attempt.
const keepWebhookDeliveries = 30 * 24 * time.Hour

// PruneWebhookDeliveries deletes ctx's delivery attempts older than
// keepWebhookDeliveries.
func PruneWebhookDeliveries(ctx context.Context) (int64, error) {
	return model.Query[models.WebhookDelivery]().Where("created_at", "<", date.Now(ctx).Add(-keepWebhookDeliveries)).Delete(ctx)
}

func FindWebhookDelivery(ctx context.Context, id int64) (models.WebhookDelivery, error) {
	return model.Query[models.WebhookDelivery]().Find(ctx, id)
}

// RotateWebhookSecret replaces the signing secret and returns the new plain value once.
func RotateWebhookSecret(ctx context.Context, id int64) (models.WebhookEndpoint, string, error) {
	endpoint, err := model.Query[models.WebhookEndpoint]().Find(ctx, id)
	if err != nil {
		return models.WebhookEndpoint{}, "", err
	}
	secret := "whsec_" + str.Random(32)
	if err := model.Update(ctx, &endpoint, db.Values{"secret": crypt.NewEncrypted(secret)}); err != nil {
		return models.WebhookEndpoint{}, "", err
	}
	return endpoint, secret, nil
}
