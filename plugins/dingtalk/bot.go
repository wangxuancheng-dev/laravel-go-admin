package dingtalk

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"
	"go.laravel.com/notification"
)

// BotRoute is a DingTalk custom group bot: its webhook URL and, when the bot
// signs its requests, its signing secret.
type BotRoute struct {
	Webhook string `json:"webhook"`
	Secret  string `json:"secret"`
}

// BotNotifiable receives notifications in a DingTalk group. Return the zero
// BotRoute to skip the channel. On-demand sends name the route with
// notification.Routes{dingtalk.BotChannelName: route}.
type BotNotifiable interface {
	DingTalkBot() BotRoute
}

// BotMessage is a Markdown group message: a title and lines of text.
type BotMessage struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Validate keeps a message well under DingTalk's 20 KB request limit.
func (m BotMessage) Validate() error {
	if strings.TrimSpace(m.Title) == "" && strings.TrimSpace(m.Text) == "" {
		return errors.New("a DingTalk bot message needs a title or text")
	}
	if len(m.Title)+len(m.Text) > 16<<10 {
		return errors.New("a DingTalk bot message holds at most 16 KB of text")
	}

	return nil
}

const BotChannelName = "dingtalk-bot"

// BotChannel sends BotMessages to group bots.
var BotChannel = notification.NewChannel(BotChannelName, BotNotifiable.DingTalkBot, sendBot)

// ValidWebhook reports whether raw is a DingTalk custom bot webhook. Only
// that host is posted to, so a webhook typed into a settings page can't
// point the server at an internal address.
func ValidWebhook(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}

	return u.Host == "oapi.dingtalk.com" && u.Path == "/robot/send" && u.Query().Get("access_token") != ""
}

// BotError is a refusal from DingTalk. Only rate limiting is worth retrying.
type BotError struct {
	Code int
	Msg  string
}

func (e *BotError) Error() string {
	return fmt.Sprintf("dingtalk bot: code %d: %s", e.Code, e.Msg)
}

func (e *BotError) Permanent() bool {
	return e.Code != 130101
}

type botRequest struct {
	MsgType  string      `json:"msgtype"`
	Markdown botMarkdown `json:"markdown"`
}

type botMarkdown struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// sendBot posts the message. DingTalk answers a refusal with a non-zero
// errcode in the body rather than an HTTP error.
func sendBot(ctx context.Context, route BotRoute, message BotMessage) error {
	if !ValidWebhook(route.Webhook) {
		return &BotError{Code: -1, Msg: "the webhook is not a DingTalk bot URL"}
	}
	target := route.Webhook
	if route.Secret != "" {
		var err error
		if target, err = signed(route.Webhook, strconv.FormatInt(date.Now(ctx).UnixMilli(), 10), route.Secret); err != nil {
			return err
		}
	}

	body := botRequest{MsgType: "markdown", Markdown: botMarkdown{Title: message.Title, Text: markdown(message)}}
	res, err := httpclient.JSON(body).EnsureSuccessful().Post(ctx, target)
	if err != nil {
		return err
	}
	answer, err := res.JSON[struct {
		Code int    `json:"errcode"`
		Msg  string `json:"errmsg"`
	}]()
	if err != nil {
		return err
	}
	if answer.Code != 0 {
		return &BotError{Code: answer.Code, Msg: answer.Msg}
	}

	return nil
}

// markdown puts the title above the text, and makes each line its own
// paragraph, as DingTalk's Markdown ignores single line breaks.
func markdown(m BotMessage) string {
	text := strings.ReplaceAll(m.Text, "\n", "\n\n")
	if m.Title == "" {
		return text
	}

	return "### " + m.Title + "\n\n" + text
}

// signed adds DingTalk's signature to the webhook's query: the timestamp in
// milliseconds, and sign.
func signed(webhook, timestamp, secret string) (string, error) {
	u, err := url.Parse(webhook)
	if err != nil {
		return "", err
	}
	query := u.Query()
	query.Set("timestamp", timestamp)
	query.Set("sign", sign(timestamp, secret))
	u.RawQuery = query.Encode()

	return u.String(), nil
}

// sign is DingTalk's bot signature: an HMAC-SHA256 of "timestamp\nsecret"
// keyed by the secret, in base64 (the query encoding escapes it).
func sign(timestamp, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "\n" + secret))

	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
