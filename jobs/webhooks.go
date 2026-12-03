package jobs

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/internal/tenancy"
	"app/models"
)

// DeliverWebhook POSTs a signed JSON payload to a webhook endpoint.
type DeliverWebhook struct {
	tenancy.Job
	EndpointID int64          `json:"endpoint_id"`
	Event      string         `json:"event"`
	Payload    map[string]any `json:"payload"`
}

func (j DeliverWebhook) Handle(ctx context.Context) error {
	endpoint, err := model.Query[models.WebhookEndpoint]().Find(ctx, j.EndpointID)
	if err != nil {
		return err
	}
	if !endpoint.Active {
		return nil
	}
	body := map[string]any{
		"event":     j.Event,
		"payload":   j.Payload,
		"delivered": time.Now().UTC().Format(time.RFC3339),
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	mac := hmac.New(sha256.New, []byte(endpoint.Secret))
	_, _ = mac.Write(raw)
	sig := hex.EncodeToString(mac.Sum(nil))

	_, err = httpclient.
		Body(raw, "application/json").
		Header("X-Webhook-Event", j.Event).
		Header("X-Webhook-Signature", "sha256="+sig).
		Timeout(15*time.Second).
		Retry(2, 500*time.Millisecond).
		EnsureSuccessful().
		Post(ctx, endpoint.URL)
	if err != nil {
		return fmt.Errorf("webhook %d: %w", endpoint.ID, err)
	}
	return nil
}

// DispatchWebhooks queues delivery jobs for every active endpoint matching event.
func DispatchWebhooks(ctx context.Context, event string, payload map[string]any) error {
	endpoints, err := model.Query[models.WebhookEndpoint]().Where("active", "=", true).Get(ctx)
	if err != nil {
		return err
	}
	for _, endpoint := range endpoints {
		if !webhookMatches(endpoint.Events, event) {
			continue
		}
		if _, err := queue.Dispatch(ctx, DeliverWebhook{
			EndpointID: endpoint.ID,
			Event:      event,
			Payload:    payload,
		}); err != nil {
			return err
		}
	}
	return nil
}

func webhookMatches(events, event string) bool {
	if events == "*" || events == "" {
		return true
	}
	for _, part := range strings.Split(events, ",") {
		if strings.TrimSpace(part) == event {
			return true
		}
	}
	return false
}
