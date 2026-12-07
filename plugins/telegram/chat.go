package telegram

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.laravel.com/httpclient"
)

// Route is a bot and the chat it posts to: a group, supergroup or channel
// the bot was added to.
type Route struct {
	// Token is the bot's token from @BotFather, such as 123456:ABC-DEF....
	Token string `json:"token"`
	// ChatID is the chat's numeric ID (-1001234567890 for a supergroup or
	// channel) or a public channel's @username.
	ChatID string `json:"chat_id"`
}

// Notifiable receives notifications in a Telegram chat. Return the zero
// Route to skip the channel. On-demand sends name the route with
// notification.Routes{telegram.ChannelName: route}.
type Notifiable interface {
	TelegramChat() Route
}

// Message is a chat message: a bold title over lines of plain text.
type Message struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Validate keeps a message under Telegram's 4096-character limit, leaving
// room for the markup around the title.
func (m Message) Validate() error {
	if strings.TrimSpace(m.Title) == "" && strings.TrimSpace(m.Text) == "" {
		return errors.New("a Telegram message needs a title or text")
	}
	if utf8.RuneCountInString(m.Title)+utf8.RuneCountInString(m.Text) > 3500 {
		return errors.New("a Telegram message holds at most 3500 characters")
	}

	return nil
}

const ChannelName = "telegram"

var (
	tokenPattern  = regexp.MustCompile(`^[0-9]{5,20}:[A-Za-z0-9_-]{30,64}$`)
	chatIDPattern = regexp.MustCompile(`^(-?[0-9]{1,20}|@[A-Za-z][A-Za-z0-9_]{4,31})$`)
)

// ValidToken reports whether token looks like a bot token. The token goes
// into the request path, so nothing else may get there.
func ValidToken(token string) bool {
	return tokenPattern.MatchString(token)
}

// ValidChatID reports whether id is a numeric chat ID or a public @username.
func ValidChatID(id string) bool {
	return chatIDPattern.MatchString(id)
}

// Error is a refusal from Telegram, or a failure to reach it. Its message
// never holds the bot token.
type Error struct {
	// Code is Telegram's error_code (an HTTP status), or 0 when the API
	// couldn't be reached or didn't answer in its own format.
	Code        int
	Description string
}

func (e *Error) Error() string {
	if e.Code == 0 {
		return "telegram: " + e.Description
	}

	return fmt.Sprintf("telegram: %d: %s", e.Code, e.Description)
}

// Permanent tells the notification queue not to retry a refusal that will
// only repeat, such as a wrong token or a chat the bot was removed from.
func (e *Error) Permanent() bool {
	return e.Code != 0 && e.Code != 429 && e.Code < 500
}

type sendMessage struct {
	ChatID             string             `json:"chat_id"`
	Text               string             `json:"text"`
	ParseMode          string             `json:"parse_mode"`
	LinkPreviewOptions linkPreviewOptions `json:"link_preview_options"`
}

type linkPreviewOptions struct {
	IsDisabled bool `json:"is_disabled"`
}

type answer struct {
	OK          bool   `json:"ok"`
	ErrorCode   int    `json:"error_code"`
	Description string `json:"description"`
}

func sender(apiURL string) func(ctx context.Context, route Route, message Message) error {
	return func(ctx context.Context, route Route, message Message) error {
		if !ValidToken(route.Token) || !ValidChatID(route.ChatID) {
			return &Error{Code: 400, Description: "the bot token or chat ID is malformed"}
		}

		body := sendMessage{
			ChatID:             route.ChatID,
			Text:               render(message),
			ParseMode:          "HTML",
			LinkPreviewOptions: linkPreviewOptions{IsDisabled: true},
		}
		// Telegram answers a refusal with a JSON body and an error status,
		// so the body is read whatever the status.
		res, err := httpclient.JSON(body).Post(ctx, apiURL+"/bot"+route.Token+"/sendMessage")
		if err != nil {
			return &Error{Description: scrub(err, route.Token)}
		}
		got, err := res.JSON[answer]()
		if err != nil {
			return &Error{Description: scrub(err, route.Token)}
		}
		if !got.OK {
			return &Error{Code: cmp.Or(got.ErrorCode, res.Status), Description: got.Description}
		}

		return nil
	}
}

func render(m Message) string {
	text := html.EscapeString(m.Text)
	if strings.TrimSpace(m.Title) == "" {
		return text
	}

	return "<b>" + html.EscapeString(m.Title) + "</b>\n" + text
}

// scrub keeps the token out of an error's message. The HTTP client redacts
// query strings and user info from URLs, but the token is in the path.
func scrub(err error, token string) string {
	return strings.ReplaceAll(err.Error(), token, "<token>")
}
