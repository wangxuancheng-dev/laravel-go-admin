package dingtalk_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"

	"plugins/dingtalk"
)

const webhook = "https://oapi.dingtalk.com/robot/send?access_token=abc-123"

type alert struct{ title, text string }

func (a alert) Messages(context.Context, notification.Routes) (notification.Messages, error) {
	return notification.Messages{Channels: []any{dingtalk.BotMessage{Title: a.title, Text: a.text}}}, nil
}

func botApp(t *testing.T, answer httpclienttest.Answer) (*laraveltest.Client, *httpclienttest.Fake) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{dingtalk.New()}})
	fake := httpclienttest.New(client).Respond("oapi.dingtalk.com/*", answer)

	return client, fake
}

func toGroup(route dingtalk.BotRoute) notification.Routes {
	return notification.Routes{dingtalk.BotChannelName: route}
}

func TestPostsASignedMarkdownMessage(t *testing.T) {
	client, fake := botApp(t, httpclienttest.JSON(map[string]any{"errcode": 0, "errmsg": "ok"}))
	moment := time.UnixMilli(1599360473123)
	client.TravelTo(moment)

	err := notification.Send(client.Context(), alert{"Backup failed", "acme: disk full\nretrying at 03:00"},
		toGroup(dingtalk.BotRoute{Webhook: webhook, Secret: "demo-secret"}))
	if err != nil {
		t.Fatal(err)
	}

	sent := fake.Sent()
	if len(sent) != 1 {
		t.Fatalf("sent %v", sent)
	}
	target, err := url.Parse(sent[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, []byte("demo-secret"))
	mac.Write([]byte("1599360473123\ndemo-secret"))
	sign := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	query := target.Query()
	if target.Host != "oapi.dingtalk.com" || target.Path != "/robot/send" || query.Get("access_token") != "abc-123" ||
		query.Get("timestamp") != strconv.FormatInt(moment.UnixMilli(), 10) || query.Get("sign") != sign {
		t.Errorf("url = %s", sent[0].URL)
	}
	if want := "sign=" + url.QueryEscape(sign); !strings.Contains(target.RawQuery, want) {
		t.Errorf("query = %s, want %s", target.RawQuery, want)
	}
	body, _ := sent[0].JSON[map[string]any]()
	markdown, _ := body["markdown"].(map[string]any)
	if body["msgtype"] != "markdown" || markdown["title"] != "Backup failed" ||
		markdown["text"] != "### Backup failed\n\nacme: disk full\n\nretrying at 03:00" {
		t.Errorf("body = %v", body)
	}
}

func TestLeavesTheSignatureOutWithoutASecret(t *testing.T) {
	client, fake := botApp(t, httpclienttest.JSON(map[string]any{"errcode": 0}))

	if err := notification.Send(client.Context(), alert{"Hi", ""}, toGroup(dingtalk.BotRoute{Webhook: webhook})); err != nil {
		t.Fatal(err)
	}

	if got := fake.Sent()[0].URL; got != webhook {
		t.Errorf("url = %s", got)
	}
}

func TestARefusalIsABotError(t *testing.T) {
	client, _ := botApp(t, httpclienttest.JSON(map[string]any{"errcode": 310000, "errmsg": "sign not match"}))

	err := notification.Send(client.Context(), alert{"Hi", ""}, toGroup(dingtalk.BotRoute{Webhook: webhook, Secret: "wrong"}))

	var refused *dingtalk.BotError
	if !errors.As(err, &refused) || refused.Code != 310000 || !refused.Permanent() {
		t.Fatalf("err = %v", err)
	}
}

func TestOnlyRateLimitingIsRetried(t *testing.T) {
	if (&dingtalk.BotError{Code: 130101}).Permanent() {
		t.Error("a rate limit should be retried")
	}
}

func TestNeverPostsOutsideDingTalk(t *testing.T) {
	client, fake := botApp(t, httpclienttest.JSON(map[string]any{"errcode": 0}))

	err := notification.Send(client.Context(), alert{"Hi", ""}, toGroup(dingtalk.BotRoute{Webhook: "https://169.254.169.254/robot/send?access_token=x"}))

	if err == nil {
		t.Fatal("want an error")
	}
	fake.AssertNothingSent()
}

func TestValidWebhook(t *testing.T) {
	for raw, want := range map[string]bool{
		webhook: true,
		"https://oapi.dingtalk.com/robot/send?access_token=abc&extra=1": true,
		"http://oapi.dingtalk.com/robot/send?access_token=abc":          false,
		"https://oapi.dingtalk.com.evil.com/robot/send?access_token=a":  false,
		"https://oapi.dingtalk.com:8443/robot/send?access_token=abc":    false,
		"https://user@oapi.dingtalk.com/robot/send?access_token=abc":    false,
		"https://oapi.dingtalk.com/robot/send":                          false,
		"https://oapi.dingtalk.com/robot/send?access_token=":            false,
		"https://oapi.dingtalk.com/robot/sendx?access_token=abc":        false,
		"https://oapi.dingtalk.com/gettoken?access_token=abc":           false,
		"": false,
	} {
		if got := dingtalk.ValidWebhook(raw); got != want {
			t.Errorf("ValidWebhook(%q) = %v, want %v", raw, got, want)
		}
	}
}
