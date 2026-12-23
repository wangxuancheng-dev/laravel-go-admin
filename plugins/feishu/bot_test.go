package feishu_test

import (
	"context"
	"errors"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"

	"plugins/feishu"
)

const webhook = "https://open.feishu.cn/open-apis/bot/v2/hook/abc-123"

type alert struct{ title, text string }

func (a alert) Messages(context.Context, notification.Routes) (notification.Messages, error) {
	return notification.Messages{Channels: []any{feishu.BotMessage{Title: a.title, Text: a.text}}}, nil
}

func botApp(t *testing.T, answer httpclienttest.Answer) (*laraveltest.Client, *httpclienttest.Fake) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{feishu.New()}})
	fake := httpclienttest.New(client).Respond("open.feishu.cn/*", answer)

	return client, fake
}

func toGroup(route feishu.BotRoute) notification.Routes {
	return notification.Routes{feishu.BotChannelName: route}
}

func TestPostsASignedRichTextMessage(t *testing.T) {
	client, fake := botApp(t, httpclienttest.JSON(map[string]any{"code": 0, "msg": "success"}))
	client.TravelTo(time.Unix(1599360473, 0))

	err := notification.Send(client.Context(), alert{"Backup failed", "acme: disk full\nretrying at 03:00"},
		toGroup(feishu.BotRoute{Webhook: webhook, Secret: "demo-secret"}))
	if err != nil {
		t.Fatal(err)
	}

	sent := fake.Sent()
	if len(sent) != 1 || sent[0].URL != webhook {
		t.Fatalf("sent %v", sent)
	}
	body, _ := sent[0].JSON[map[string]any]()
	if body["timestamp"] != "1599360473" || body["sign"] != "3/MaVZ8JLIy4TUG+7KSFJqvUkTKd+HWY8g+56DZWq8s=" || body["msg_type"] != "post" {
		t.Errorf("body = %v", body)
	}
	post := body["content"].(map[string]any)["post"].(map[string]any)["zh_cn"].(map[string]any)
	lines := post["content"].([]any)
	if post["title"] != "Backup failed" || len(lines) != 2 {
		t.Errorf("post = %v", post)
	}
}

func TestLeavesTheSignatureOutWithoutASecret(t *testing.T) {
	client, fake := botApp(t, httpclienttest.JSON(map[string]any{"code": 0}))

	if err := notification.Send(client.Context(), alert{"Hi", ""}, toGroup(feishu.BotRoute{Webhook: webhook})); err != nil {
		t.Fatal(err)
	}

	body, _ := fake.Sent()[0].JSON[map[string]any]()
	if _, ok := body["sign"]; ok {
		t.Errorf("body = %v", body)
	}
}

func TestARefusalIsABotError(t *testing.T) {
	client, _ := botApp(t, httpclienttest.JSON(map[string]any{"code": 19021, "msg": "sign match fail"}))

	err := notification.Send(client.Context(), alert{"Hi", ""}, toGroup(feishu.BotRoute{Webhook: webhook, Secret: "wrong"}))

	var refused *feishu.BotError
	if !errors.As(err, &refused) || refused.Code != 19021 || !refused.Permanent() {
		t.Fatalf("err = %v", err)
	}
}

func TestNeverPostsOutsideFeishu(t *testing.T) {
	client, fake := botApp(t, httpclienttest.JSON(map[string]any{"code": 0}))

	err := notification.Send(client.Context(), alert{"Hi", ""}, toGroup(feishu.BotRoute{Webhook: "https://169.254.169.254/open-apis/bot/v2/hook/x"}))

	if err == nil {
		t.Fatal("want an error")
	}
	fake.AssertNothingSent()
}

func TestValidWebhook(t *testing.T) {
	for raw, want := range map[string]bool{
		webhook: true,
		"https://open.larksuite.com/open-apis/bot/v2/hook/abc":      true,
		"http://open.feishu.cn/open-apis/bot/v2/hook/abc":           false,
		"https://open.feishu.cn.evil.com/open-apis/bot/v2/hook/abc": false,
		"https://open.feishu.cn:8443/open-apis/bot/v2/hook/abc":     false,
		"https://user@open.feishu.cn/open-apis/bot/v2/hook/abc":     false,
		"https://open.feishu.cn/open-apis/bot/v2/hook/":             false,
		"https://open.feishu.cn/open-apis/authen/v1/user_info":      false,
		"": false,
	} {
		if got := feishu.ValidWebhook(raw); got != want {
			t.Errorf("ValidWebhook(%q) = %v, want %v", raw, got, want)
		}
	}
}
