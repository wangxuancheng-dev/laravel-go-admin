package wecom

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"go.laravel.com/httpclient"
	"go.laravel.com/notification"
)

// BotRoute is a WeCom group bot: its webhook URL, which carries its key.
type BotRoute struct {
	Webhook string `json:"webhook"`
}

// BotNotifiable receives notifications in a WeCom group. Return the zero
// BotRoute to skip the channel. On-demand sends name the route with
// notification.Routes{wecom.BotChannelName: route}.
type BotNotifiable interface {
	WeComBot() BotRoute
}

// BotMessage is a Markdown group message: a title and lines of text.
type BotMessage struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// maxContent is WeCom's limit on a Markdown message, in bytes.
const maxContent = 4096

// Validate keeps a message within WeCom's Markdown limit.
func (m BotMessage) Validate() error {
	if strings.TrimSpace(m.Title) == "" && strings.TrimSpace(m.Text) == "" {
		return errors.New("a WeCom bot message needs a title or text")
	}
	if len(markdown(m)) > maxContent {
		return errors.New("a WeCom bot message holds at most 4096 bytes of text")
	}

	return nil
}

const BotChannelName = "wecom-bot"

// BotChannel sends BotMessages to group bots.
var BotChannel = notification.NewChannel(BotChannelName, BotNotifiable.WeComBot, sendBot)

// ValidWebhook reports whether raw is a WeCom group bot webhook. Only that
// host is posted to, so a webhook typed into a settings page can't point the
// server at an internal address.
func ValidWebhook(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}

	return u.Host == "qyapi.weixin.qq.com" && u.Path == "/cgi-bin/webhook/send" && u.Query().Get("key") != ""
}

// BotError is a refusal from WeCom. Only rate limiting is worth retrying.
type BotError struct {
	Code int
	Msg  string
}

func (e *BotError) Error() string {
	return fmt.Sprintf("wecom bot: code %d: %s", e.Code, e.Msg)
}

func (e *BotError) Permanent() bool {
	return e.Code != 45009
}

type botRequest struct {
	MsgType  string      `json:"msgtype"`
	Markdown botMarkdown `json:"markdown"`
}

type botMarkdown struct {
	Content string `json:"content"`
}

// sendBot posts the message. WeCom answers a refusal with a non-zero errcode
// in the body rather than an HTTP error.
func sendBot(ctx context.Context, route BotRoute, message BotMessage) error {
	if !ValidWebhook(route.Webhook) {
		return &BotError{Code: -1, Msg: "the webhook is not a WeCom bot URL"}
	}
	body := botRequest{MsgType: "markdown", Markdown: botMarkdown{Content: markdown(message)}}
	res, err := httpclient.JSON(body).EnsureSuccessful().Post(ctx, route.Webhook)
	if err != nil {
		return err
	}
	answer, err := res.JSON[apiError]()
	if err != nil {
		return err
	}
	if answer.Code != 0 {
		return &BotError{Code: answer.Code, Msg: answer.Message}
	}

	return nil
}

// markdown puts the title above the text as a heading.
func markdown(m BotMessage) string {
	if m.Title == "" {
		return m.Text
	}

	return "### " + m.Title + "\n" + m.Text
}
