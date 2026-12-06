package feishu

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

// BotRoute is a Feishu (or Lark) custom group bot: its webhook URL and, when
// the bot has signature verification on, its signing secret.
type BotRoute struct {
	Webhook string `json:"webhook"`
	Secret  string `json:"secret"`
}

// BotNotifiable receives notifications in a Feishu group. Return the zero
// BotRoute to skip the channel. On-demand sends name the route with
// notification.Routes{feishu.BotChannelName: route}.
type BotNotifiable interface {
	FeishuBot() BotRoute
}

// BotMessage is a rich text group message: a title and lines of text.
type BotMessage struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Validate keeps a message well under Feishu's 20 KB request limit.
func (m BotMessage) Validate() error {
	if strings.TrimSpace(m.Title) == "" && strings.TrimSpace(m.Text) == "" {
		return errors.New("a Feishu bot message needs a title or text")
	}
	if len(m.Title)+len(m.Text) > 16<<10 {
		return errors.New("a Feishu bot message holds at most 16 KB of text")
	}

	return nil
}

const BotChannelName = "feishu-bot"

// BotChannel sends BotMessages to group bots.
var BotChannel = notification.NewChannel(BotChannelName, BotNotifiable.FeishuBot, sendBot)

// ValidWebhook reports whether url is a Feishu or Lark custom bot webhook.
// Only those hosts are posted to, so a webhook typed into a settings page
// can't point the server at an internal address.
func ValidWebhook(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	if u.Host != "open.feishu.cn" && u.Host != "open.larksuite.com" {
		return false
	}
	token, ok := strings.CutPrefix(u.Path, "/open-apis/bot/v2/hook/")

	return ok && token != "" && !strings.Contains(token, "/")
}

// BotError is a refusal from Feishu. Only rate limiting is worth retrying.
type BotError struct {
	Code int
	Msg  string
}

func (e *BotError) Error() string {
	return fmt.Sprintf("feishu bot: code %d: %s", e.Code, e.Msg)
}

func (e *BotError) Permanent() bool {
	return e.Code != 11232
}

type botRequest struct {
	Timestamp string  `json:"timestamp,omitempty"`
	Sign      string  `json:"sign,omitempty"`
	MsgType   string  `json:"msg_type"`
	Content   botPost `json:"content"`
}

type botPost struct {
	Post map[string]botBody `json:"post"`
}

type botBody struct {
	Title   string      `json:"title"`
	Content [][]botNode `json:"content"`
}

type botNode struct {
	Tag  string `json:"tag"`
	Text string `json:"text"`
}

// sendBot posts the message. Feishu answers a refusal with a non-zero code
// in the body rather than an HTTP error...
func sendBot(ctx context.Context, route BotRoute, message BotMessage) error {
	if !ValidWebhook(route.Webhook) {
		return &BotError{Code: -1, Msg: "the webhook is not a Feishu or Lark bot URL"}
	}

	body := botRequest{MsgType: "post", Content: botPost{Post: map[string]botBody{
		"zh_cn": {Title: message.Title, Content: paragraphs(message.Text)},
	}}}
	if route.Secret != "" {
		timestamp := strconv.FormatInt(date.Now(ctx).Unix(), 10)
		body.Timestamp = timestamp
		body.Sign = sign(timestamp, route.Secret)
	}

	res, err := httpclient.JSON(body).EnsureSuccessful().Post(ctx, route.Webhook)
	if err != nil {
		return err
	}
	answer, err := res.JSON[struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}]()
	if err != nil {
		return err
	}
	if answer.Code != 0 {
		return &BotError{Code: answer.Code, Msg: answer.Msg}
	}

	return nil
}

func paragraphs(text string) [][]botNode {
	var out [][]botNode
	for line := range strings.SplitSeq(text, "\n") {
		out = append(out, []botNode{{Tag: "text", Text: line}})
	}

	return out
}

// sign is Feishu's bot signature: an HMAC-SHA256 of nothing, keyed by
// "timestamp\nsecret"...
func sign(timestamp, secret string) string {
	mac := hmac.New(sha256.New, []byte(timestamp+"\n"+secret))

	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}
