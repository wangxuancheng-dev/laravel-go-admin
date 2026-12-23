package wecom_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"

	"plugins/wecom"
)

const webhook = "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=abc-123"

type alert struct{ title, text string }

func (a alert) Messages(context.Context, notification.Routes) (notification.Messages, error) {
	return notification.Messages{Channels: []any{wecom.BotMessage{Title: a.title, Text: a.text}}}, nil
}

func botApp(t *testing.T, answer httpclienttest.Answer) (*laraveltest.Client, *httpclienttest.Fake) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{wecom.New()}})
	fake := httpclienttest.New(client).Respond("qyapi.weixin.qq.com/*", answer)

	return client, fake
}

func toGroup(route wecom.BotRoute) notification.Routes {
	return notification.Routes{wecom.BotChannelName: route}
}

func TestPostsAMarkdownMessage(t *testing.T) {
	client, fake := botApp(t, httpclienttest.JSON(map[string]any{"errcode": 0, "errmsg": "ok"}))

	err := notification.Send(client.Context(), alert{"Backup failed", "acme: disk full"}, toGroup(wecom.BotRoute{Webhook: webhook}))
	if err != nil {
		t.Fatal(err)
	}

	sent := fake.Sent()
	if len(sent) != 1 || sent[0].URL != webhook {
		t.Fatalf("sent %v", sent)
	}
	body, _ := sent[0].JSON[map[string]any]()
	markdown, _ := body["markdown"].(map[string]any)
	if body["msgtype"] != "markdown" || markdown["content"] != "### Backup failed\nacme: disk full" {
		t.Errorf("body = %v", body)
	}
}

func TestARefusalIsABotError(t *testing.T) {
	client, _ := botApp(t, httpclienttest.JSON(map[string]any{"errcode": 93000, "errmsg": "invalid webhook url"}))

	err := notification.Send(client.Context(), alert{"Hi", ""}, toGroup(wecom.BotRoute{Webhook: webhook}))

	var refused *wecom.BotError
	if !errors.As(err, &refused) || refused.Code != 93000 || !refused.Permanent() {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "abc-123") {
		t.Errorf("error leaks the key: %v", err)
	}
}

func TestOnlyRateLimitingIsRetried(t *testing.T) {
	if (&wecom.BotError{Code: 45009}).Permanent() {
		t.Error("a rate limit should be retried")
	}
}

func TestNeverPostsOutsideWeCom(t *testing.T) {
	client, fake := botApp(t, httpclienttest.JSON(map[string]any{"errcode": 0}))

	err := notification.Send(client.Context(), alert{"Hi", ""}, toGroup(wecom.BotRoute{Webhook: "https://169.254.169.254/cgi-bin/webhook/send?key=x"}))

	if err == nil {
		t.Fatal("want an error")
	}
	fake.AssertNothingSent()
}

func TestAMessageOverTheLimitIsInvalid(t *testing.T) {
	if err := (wecom.BotMessage{Title: "t", Text: strings.Repeat("x", 5000)}).Validate(); err == nil {
		t.Error("want an error")
	}
	if err := (wecom.BotMessage{}).Validate(); err == nil {
		t.Error("an empty message should be invalid")
	}
}

func TestValidWebhook(t *testing.T) {
	for raw, want := range map[string]bool{
		webhook: true,
		"https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=abc&extra=1": true,
		"http://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=abc":          false,
		"https://qyapi.weixin.qq.com.evil.com/cgi-bin/webhook/send?key=a":  false,
		"https://qyapi.weixin.qq.com:8443/cgi-bin/webhook/send?key=abc":    false,
		"https://user@qyapi.weixin.qq.com/cgi-bin/webhook/send?key=abc":    false,
		"https://qyapi.weixin.qq.com/cgi-bin/webhook/send":                 false,
		"https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=":            false,
		"https://qyapi.weixin.qq.com/cgi-bin/gettoken?key=abc":             false,
		"": false,
	} {
		if got := wecom.ValidWebhook(raw); got != want {
			t.Errorf("ValidWebhook(%q) = %v, want %v", raw, got, want)
		}
	}
}
