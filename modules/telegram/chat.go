package telegram

import (
	"context"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/inertia"
	"go.laravel.com/notification"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/module"
	"app/modules/settings"
	"app/notifications"
	"app/oplog"
	telegramplugin "plugins/telegram"
)

const (
	KeyChatID = "telegram_chat_id"
	// KeyBotToken holds the bot token encrypted with APP_KEY.
	KeyBotToken = "telegram_bot_token"
)

// Chat is the workspace's Telegram chat: team alerts such as a plan ending
// are posted there by its bot as well as to each user.
type Chat struct {
	ChatID   string `json:"chat_id"`
	HasToken bool   `json:"has_token"`
}

// loadRoute returns the workspace's bot and chat, or the zero route when
// none is set.
func loadRoute(ctx context.Context) (telegramplugin.Route, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return telegramplugin.Route{}, err
	}
	sealed := values[KeyBotToken]
	if values[KeyChatID] == "" || sealed == "" {
		return telegramplugin.Route{}, nil
	}
	token, err := crypt.DecryptString(ctx, sealed)
	if err != nil {
		return telegramplugin.Route{}, err
	}
	return telegramplugin.Route{Token: token, ChatID: values[KeyChatID]}, nil
}

func loadChat(ctx context.Context) (Chat, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Chat{}, err
	}
	return Chat{ChatID: values[KeyChatID], HasToken: values[KeyBotToken] != ""}, nil
}

// ChatForm leaves the saved token alone when Token is empty, so the page
// never has to send it back. An empty ChatID turns the chat off.
type ChatForm struct {
	ChatID string `json:"chat_id"`
	Token  string `json:"token"`
}

func (f *ChatForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ChatID, rule.Max(40), rule.Func(validChatID)),
		rule.Field(&f.Token, rule.Max(100), rule.Func(validToken)),
	)
}

func validChatID(_ context.Context, field validation.Field) error {
	if value := field.String(); value != "" && !telegramplugin.ValidChatID(value) {
		return field.Fail("Use a numeric chat ID such as -1001234567890, or a public channel's @username.")
	}
	return nil
}

func validToken(_ context.Context, field validation.Field) error {
	if value := field.String(); value != "" && !telegramplugin.ValidToken(value) {
		return field.Fail("Use the token @BotFather gave the bot, such as 123456789:AA....")
	}
	return nil
}

func saveChat(ctx context.Context, form *ChatForm) error {
	values := map[string]string{KeyChatID: form.ChatID}
	switch {
	case form.ChatID == "":
		values[KeyBotToken] = ""
	case form.Token != "":
		sealed, err := crypt.EncryptString(ctx, form.Token)
		if err != nil {
			return err
		}
		values[KeyBotToken] = sealed
	}
	return settings.PutMany(ctx, values)
}

func UpdateChat(r *web.Request) *web.Response {
	form, err := r.Validate[ChatForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := loadChat(r)
	if err != nil {
		return web.Fail(err)
	}
	if form.ChatID != "" && form.Token == "" && !before.HasToken {
		return web.Fail(&web.InputError{Fields: validation.Errors{{Field: "token", Messages: []string{"Enter the bot token."}}}})
	}
	if err := saveChat(r, &form); err != nil {
		return web.Fail(err)
	}
	after, err := loadChat(r)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, chatChanges(before), chatChanges(after))
	inertia.Flash(r, "status", "Telegram chat saved.")
	return web.RedirectRoute("settings.edit")
}

// StoreChatTest posts a test message to the saved chat.
func StoreChatTest(r *web.Request) *web.Response {
	route, err := loadRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if route.ChatID == "" {
		inertia.Flash(r, "error", "Save a Telegram chat first.")
		return web.RedirectRoute("settings.edit")
	}
	site, _ := settings.Get(r, settings.KeySiteName, "")
	notice := notifications.GroupNotice{Message: chatMessage("Test message", strings.TrimSpace(site+" can post to this chat."))}
	if err := notification.Send(r, notice, notification.Routes{telegramplugin.ChannelName: route}); err != nil {
		inertia.Flash(r, "error", "Telegram refused the message: "+err.Error())
		return web.RedirectRoute("settings.edit")
	}
	inertia.Flash(r, "status", "Test message sent.")
	return web.RedirectRoute("settings.edit")
}

func chatChanges(chat Chat) map[string]any {
	return map[string]any{KeyChatID: chat.ChatID, "telegram_bot_token_set": chat.HasToken}
}

// chatChannel posts team alerts to the workspace's chat, and platform alerts
// to the operators' chat in TELEGRAM_BOT_TOKEN and TELEGRAM_CHAT_ID.
var chatChannel = module.GroupChannel{
	Channel: telegramplugin.ChannelName,
	Workspace: func(ctx context.Context) (any, error) {
		route, err := loadRoute(ctx)
		if err != nil || route.ChatID == "" {
			return nil, err
		}
		return route, nil
	},
	Operators: func(env *config.Env) any {
		route := telegramplugin.Route{
			Token:  env.String("TELEGRAM_BOT_TOKEN", ""),
			ChatID: env.String("TELEGRAM_CHAT_ID", ""),
		}
		if route.Token == "" || route.ChatID == "" {
			return nil
		}
		return route
	},
	Message: func(title, body string) any { return chatMessage(title, body) },
}

func chatMessage(title, body string) telegramplugin.Message {
	return telegramplugin.Message{Title: title, Text: body}
}

// chatSection is the chat's form on Settings.
var chatSection = module.Section{
	Page: "settings",
	Props: func(r *web.Request) (any, error) {
		chat, err := loadChat(r)
		if err != nil {
			return nil, err
		}
		return map[string]any{"chat": chat}, nil
	},
}
