package telegram_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"

	"plugins/telegram"
)

const token = "123456789:AAH-demo_token_abcdefghijklmnopqrstu"

var chat = telegram.Route{Token: token, ChatID: "-1001234567890"}

type alert struct{ title, text string }

func (a alert) Messages(context.Context, notification.Routes) (notification.Messages, error) {
	return notification.Messages{Channels: []any{telegram.Message{Title: a.title, Text: a.text}}}, nil
}

func app(t *testing.T, answer httpclienttest.Answer, configure ...func(*telegram.Config)) (*laraveltest.Client, *httpclienttest.Fake) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{telegram.New(configure...)}})
	return client, httpclienttest.New(client).Respond("*/sendMessage", answer)
}

func send(client *laraveltest.Client, route telegram.Route, a alert) error {
	return notification.Send(client.Context(), a, notification.Routes{telegram.ChannelName: route})
}

var accepted = httpclienttest.JSON(map[string]any{"ok": true, "result": map[string]any{"message_id": 7}})

func TestPostsAnHTMLMessageToTheChat(t *testing.T) {
	client, fake := app(t, accepted)

	if err := send(client, chat, alert{"Backup <failed>", "acme: disk full & retrying\nat 03:00"}); err != nil {
		t.Fatal(err)
	}

	sent := fake.Sent()
	if len(sent) != 1 || sent[0].URL != "https://api.telegram.org/bot"+token+"/sendMessage" {
		t.Fatalf("sent %v", sent)
	}
	body, _ := sent[0].JSON[map[string]any]()
	want := "<b>Backup &lt;failed&gt;</b>\nacme: disk full &amp; retrying\nat 03:00"
	if body["chat_id"] != "-1001234567890" || body["parse_mode"] != "HTML" || body["text"] != want {
		t.Errorf("body = %v", body)
	}
}

func TestTheAPIURLCanPointAtAnotherServer(t *testing.T) {
	client, fake := app(t, accepted, func(cfg *telegram.Config) { cfg.APIURL = "https://tg-relay.example.com/" })

	if err := send(client, chat, alert{"Hi", ""}); err != nil {
		t.Fatal(err)
	}

	if url := fake.Sent()[0].URL; url != "https://tg-relay.example.com/bot"+token+"/sendMessage" {
		t.Fatalf("posted to %s", url)
	}
}

func TestAnInvalidAPIURLStopsTheAppStarting(t *testing.T) {
	if _, err := (telegram.Config{APIURL: "api.telegram.org"}).Complete(); err == nil {
		t.Fatal("want an error for a URL without a scheme")
	}
}

func TestARefusalIsAPermanentError(t *testing.T) {
	client, _ := app(t, httpclienttest.JSON(map[string]any{
		"ok": false, "error_code": 403, "description": "Forbidden: bot was kicked from the supergroup chat",
	}).WithStatus(403))

	err := send(client, chat, alert{"Hi", ""})

	var refused *telegram.Error
	if !errors.As(err, &refused) || refused.Code != 403 || !refused.Permanent() {
		t.Fatalf("err = %#v", err)
	}
}

func TestRateLimitingIsRetried(t *testing.T) {
	client, _ := app(t, httpclienttest.JSON(map[string]any{
		"ok": false, "error_code": 429, "description": "Too Many Requests: retry after 5",
	}).WithStatus(429))

	var refused *telegram.Error
	if err := send(client, chat, alert{"Hi", ""}); !errors.As(err, &refused) || refused.Permanent() {
		t.Fatalf("err = %#v", err)
	}
}

// The token is in the URL path, which the HTTP client doesn't redact, so
// errors that quote the URL must not reach logs or pages with it.
func TestErrorsNeverQuoteTheToken(t *testing.T) {
	for name, answer := range map[string]httpclienttest.Answer{
		"unreachable": httpclienttest.FailedConnection(),
		"not json":    httpclienttest.Text("<html>502 Bad Gateway</html>").WithStatus(502),
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := app(t, answer)

			err := send(client, chat, alert{"Hi", ""})

			var failed *telegram.Error
			if !errors.As(err, &failed) || failed.Permanent() {
				t.Fatalf("err = %#v", err)
			}
			if strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "AAH-demo") {
				t.Fatalf("the error quotes the token: %v", err)
			}
		})
	}
}

func TestAMalformedRouteIsRefusedWithoutARequest(t *testing.T) {
	client, fake := app(t, accepted)

	for _, route := range []telegram.Route{
		{Token: "123:abc/../../admin", ChatID: "-100"},
		{Token: token, ChatID: "not a chat"},
	} {
		if err := send(client, route, alert{"Hi", ""}); err == nil {
			t.Errorf("route %+v was accepted", route)
		}
	}
	fake.AssertNothingSent()
}

func TestValidatesTokensAndChatIDs(t *testing.T) {
	if !telegram.ValidToken(token) || telegram.ValidToken("123456:short") {
		t.Error("ValidToken")
	}
	for id, want := range map[string]bool{"-1001234567890": true, "42": true, "@acme_alerts": true, "@ab": false, "acme": false, "-100 1": false} {
		if telegram.ValidChatID(id) != want {
			t.Errorf("ValidChatID(%q) = %v", id, !want)
		}
	}
}
