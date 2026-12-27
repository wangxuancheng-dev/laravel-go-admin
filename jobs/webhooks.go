package jobs

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/actions"
	"app/internal/features"
	"app/internal/i18n"
	"app/internal/safeurl"
	"app/internal/tenancy"
	"app/models"
	"app/notifications"
)

// DeliverWebhook POSTs a signed JSON payload to a webhook endpoint.
type DeliverWebhook struct {
	tenancy.Job
	EndpointID int64          `json:"endpoint_id"`
	Event      string         `json:"event"`
	Payload    map[string]any `json:"payload"`
	Attempt    int            `json:"attempt"`
}

func (j DeliverWebhook) Handle(ctx context.Context) error {
	endpoint, err := model.Query[models.WebhookEndpoint]().Find(ctx, j.EndpointID)
	if db.IsNotFound(err) {
		return queue.Delete()
	}
	if err != nil {
		return err
	}
	if !endpoint.Active {
		return nil
	}
	attempt := j.Attempt
	if attempt < 1 {
		attempt = 1
	}
	// Stored whole: a retry replays this exact JSON.
	payloadJSON, _ := json.Marshal(j.Payload)

	if err := safeurl.CheckHTTP(endpoint.URL); err != nil {
		_ = recordDelivery(ctx, endpoint.ID, j.Event, string(payloadJSON), "failed", attempt, nil, err.Error())
		return err
	}

	body := map[string]any{
		"event":     j.Event,
		"payload":   j.Payload,
		"delivered": date.Now(ctx).UTC().Format(time.RFC3339),
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	mac := hmac.New(sha256.New, []byte(endpoint.Secret.Value))
	_, _ = mac.Write(raw)
	sig := hex.EncodeToString(mac.Sum(nil))

	res, err := httpclient.
		Body(raw, "application/json").
		Header("X-Webhook-Event", j.Event).
		Header("X-Webhook-Signature", "sha256="+sig).
		Timeout(15*time.Second).
		Transport(safeurl.Transport()).
		CheckRedirect(func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }).
		Retry(2, 500*time.Millisecond).
		Post(ctx, endpoint.URL)

	status := 0
	if res != nil {
		status = res.Status
	}
	var statusErr *httpclient.StatusError
	if errors.As(err, &statusErr) && statusErr.Response != nil {
		status = statusErr.Response.Status
	}

	if err != nil || res == nil || !res.Successful() {
		msg := "request failed"
		if err != nil {
			msg = err.Error()
		} else if res != nil {
			msg = fmt.Sprintf("unexpected status %d", res.Status)
		}
		var code *int
		if status > 0 {
			code = &status
		}
		_ = recordDelivery(ctx, endpoint.ID, j.Event, string(payloadJSON), "failed", attempt, code, msg)
		if err != nil {
			return fmt.Errorf("webhook %d: %w", endpoint.ID, err)
		}
		return fmt.Errorf("webhook %d: %s", endpoint.ID, msg)
	}

	return recordDelivery(ctx, endpoint.ID, j.Event, string(payloadJSON), "success", attempt, &status, "")
}

// webhookAlertEvery is how often an endpoint that keeps failing is reported:
// every event fails while its receiver is down, and one notice says enough.
const webhookAlertEvery = time.Hour

// Failed tells the people who manage webhooks that a delivery gave up, so a
// broken endpoint is fixed before its receiver misses more events.
func (j DeliverWebhook) Failed(ctx context.Context, err error) error {
	return tenancy.BindTenant(ctx, func(ctx context.Context) error {
		endpoint, findErr := model.Query[models.WebhookEndpoint]().Find(ctx, j.EndpointID)
		if findErr != nil {
			return nil
		}
		key := "webhook-failed:" + strconv.FormatInt(endpoint.ID, 10)
		if first, cacheErr := tenancy.Cache(ctx).Add(ctx, key, true, webhookAlertEvery); cacheErr != nil || !first {
			return cacheErr
		}
		return actions.NotifyUsersWith(ctx, "webhooks.manage", notifications.Notice{
			Type:  models.NotifyWebhookFailed,
			Title: i18n.Key("Webhook delivery failed"),
			Body:  i18n.Key("The :event webhook to :url failed: :detail", "event", j.Event, "url", endpoint.URL, "detail", err.Error()),
			Href:  "/webhooks",
		})
	})
}

// DispatchWebhooks queues delivery jobs for every active endpoint matching event.
func DispatchWebhooks(ctx context.Context, event string, payload map[string]any) error {
	// Endpoints a tenant made on a plan it has since left stay, but are quiet.
	if !features.Enabled(ctx, features.Webhooks) {
		return nil
	}
	endpoints, err := model.Query[models.WebhookEndpoint]().Where("active", "=", true).Get(ctx)
	if err != nil {
		return err
	}
	for _, endpoint := range endpoints {
		if !webhookMatches(endpoint.Events, event) {
			continue
		}
		if _, err := tenancy.Dispatch(ctx, DeliverWebhook{
			EndpointID: endpoint.ID,
			Event:      event,
			Payload:    payload,
			Attempt:    1,
		}); err != nil {
			return err
		}
	}
	return nil
}

// WebhookTestEvent is sent only on request, so a receiver can check its URL
// and signature before real events arrive; endpoints never subscribe to it.
const WebhookTestEvent = "webhook.test"

// SendTestWebhook queues one signed test delivery to an endpoint, whatever
// events it subscribes to; its result is recorded like any other delivery.
func SendTestWebhook(ctx context.Context, id int64) error {
	endpoint, err := model.Query[models.WebhookEndpoint]().Find(ctx, id)
	if err != nil {
		return err
	}
	_, err = tenancy.Dispatch(ctx, DeliverWebhook{
		EndpointID: endpoint.ID,
		Event:      WebhookTestEvent,
		Payload:    map[string]any{"webhook_id": endpoint.ID, "test": true},
		Attempt:    1,
	})
	return err
}

// RetryDelivery re-queues a stored delivery.
func RetryDelivery(ctx context.Context, delivery models.WebhookDelivery) error {
	var payload map[string]any
	if delivery.Payload != "" {
		_ = json.Unmarshal([]byte(delivery.Payload), &payload)
	}
	if payload == nil {
		payload = map[string]any{}
	}
	_, err := tenancy.Dispatch(ctx, DeliverWebhook{
		EndpointID: delivery.WebhookEndpointID,
		Event:      delivery.Event,
		Payload:    payload,
		Attempt:    delivery.Attempt + 1,
	})
	return err
}

func recordDelivery(ctx context.Context, endpointID int64, event, payload, status string, attempt int, responseStatus *int, errMsg string) error {
	d := models.WebhookDelivery{
		WebhookEndpointID: endpointID,
		Event:             event,
		Payload:           payload,
		Status:            status,
		Attempt:           attempt,
		ResponseStatus:    responseStatus,
	}
	if errMsg != "" {
		d.Error = &errMsg
	}
	return model.Create(ctx, &d)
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
