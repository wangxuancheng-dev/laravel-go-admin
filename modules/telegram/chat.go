package telegram

import (
	"context"
	"slices"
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
	// KeyChatID is the default chat; KeyChatID + "." + an alert type is
	// that alert's own chat.
	KeyChatID = "telegram_chat_id"
	// KeyBotToken holds the bot token encrypted with APP_KEY. One bot posts
	// to every chat.
	KeyBotToken = "telegram_bot_token"
)

// Chat is the workspace's Telegram chats: team alerts such as a plan ending
// are posted by its bot to the chat set for their type, else to ChatID.
type Chat struct {
	ChatID   string      `json:"chat_id"`
	HasToken bool        `json:"has_token"`
	Alerts   []AlertChat `json:"alerts"`
}

// AlertChat is the chat for one alert type; empty uses the default chat.
type AlertChat struct {
	Alert  string `json:"alert"`
	ChatID string `json:"chat_id"`
}

func (a *AlertChat) Rules() validation.Rules {
	return validation.For(a,
		rule.Field(&a.Alert, rule.Required, rule.In(module.GroupAlerts(module.Tenant)...)),
		rule.Field(&a.ChatID, rule.Max(40), rule.Func(validChatID)),
	)
}

func alertKey(alert string) string { return KeyChatID + "." + alert }

func loadChat(ctx context.Context) (Chat, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Chat{}, err
	}
	chat := Chat{ChatID: values[KeyChatID], HasToken: values[KeyBotToken] != "", Alerts: []AlertChat{}}
	for _, alert := range module.GroupAlerts(module.Tenant) {
		chat.Alerts = append(chat.Alerts, AlertChat{Alert: alert, ChatID: values[alertKey(alert)]})
	}
	return chat, nil
}

// chats lists every chat the workspace set, the default first, once each.
func (c Chat) chats() []string {
	var out []string
	for _, id := range append([]string{c.ChatID}, alertChatIDs(c.Alerts)...) {
		if id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func alertChatIDs(alerts []AlertChat) []string {
	ids := make([]string, len(alerts))
	for i, a := range alerts {
		ids[i] = a.ChatID
	}
	return ids
}

// loadRoutes returns where the workspace's bot posts each alert: no route
// at all until a token and a chat are saved.
func loadRoutes(ctx context.Context) (module.GroupRoutes, error) {
	chat, err := loadChat(ctx)
	if err != nil || !chat.HasToken || len(chat.chats()) == 0 {
		return module.GroupRoutes{}, err
	}
	token, err := loadToken(ctx)
	if err != nil {
		return module.GroupRoutes{}, err
	}
	return routesFor(token, chat.ChatID, chat.Alerts), nil
}

func loadToken(ctx context.Context) (string, error) {
	sealed, err := settings.Get(ctx, KeyBotToken, "")
	if err != nil || sealed == "" {
		return "", err
	}
	return crypt.DecryptString(ctx, sealed)
}

func routesFor(token, defaultChat string, alerts []AlertChat) module.GroupRoutes {
	routes := module.GroupRoutes{ByAlert: map[string]any{}}
	if defaultChat != "" {
		routes.Default = telegramplugin.Route{Token: token, ChatID: defaultChat}
	}
	for _, a := range alerts {
		if a.ChatID != "" {
			routes.ByAlert[a.Alert] = telegramplugin.Route{Token: token, ChatID: a.ChatID}
		}
	}
	return routes
}

// ChatForm leaves the saved token alone when Token is empty, so the page
// never has to send it back. With every chat empty, the bot is off and its
// token is forgotten.
type ChatForm struct {
	ChatID string      `json:"chat_id"`
	Token  string      `json:"token"`
	Alerts []AlertChat `json:"alerts"`
}

func (f *ChatForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ChatID, rule.Max(40), rule.Func(validChatID)),
		rule.Field(&f.Token, rule.Max(100), rule.Func(validToken)),
		rule.Field(&f.Alerts, rule.Max(50)),
	)
}

func (f *ChatForm) chat() Chat {
	return Chat{ChatID: f.ChatID, Alerts: f.Alerts}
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
	for _, alert := range module.GroupAlerts(module.Tenant) {
		values[alertKey(alert)] = ""
	}
	for _, a := range form.Alerts {
		values[alertKey(a.Alert)] = a.ChatID
	}
	switch {
	case len(form.chat().chats()) == 0:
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
	if len(form.chat().chats()) > 0 && form.Token == "" && !before.HasToken {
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

// StoreChatTest posts a test message to every saved chat, so a chat the bot
// wasn't added to shows up now rather than when an alert is lost.
func StoreChatTest(r *web.Request) *web.Response {
	routes, err := loadRoutes(r)
	if err != nil {
		return web.Fail(err)
	}
	chats := routes.All()
	if len(chats) == 0 {
		inertia.Flash(r, "error", "Save a Telegram chat first.")
		return web.RedirectRoute("settings.edit")
	}
	site, _ := settings.Get(r, settings.KeySiteName, "")
	notice := notifications.GroupNotice{Message: chatMessage("Test message", strings.TrimSpace(site+" can post to this chat."))}
	for _, route := range chats {
		if err := notification.Send(r, notice, notification.Routes{telegramplugin.ChannelName: route}); err != nil {
			id := route.(telegramplugin.Route).ChatID
			inertia.Flash(r, "error", "Telegram refused the message to "+id+": "+err.Error())
			return web.RedirectRoute("settings.edit")
		}
	}
	inertia.Flash(r, "status", "Test message sent.")
	return web.RedirectRoute("settings.edit")
}

func chatChanges(chat Chat) map[string]any {
	changes := map[string]any{KeyChatID: chat.ChatID, "telegram_bot_token_set": chat.HasToken}
	for _, a := range chat.Alerts {
		changes[alertKey(a.Alert)] = a.ChatID
	}
	return changes
}

// chatChannel posts team alerts to the workspace's chats, and platform
// alerts to the operators' chats: TELEGRAM_CHAT_ID, or the chat
// TELEGRAM_CHAT_IDS gives the alert's type ("plan.ending=-100111,...").
var chatChannel = module.GroupChannel{
	Channel:   telegramplugin.ChannelName,
	Workspace: loadRoutes,
	Operators: func(env *config.Env) module.GroupRoutes {
		token := env.String("TELEGRAM_BOT_TOKEN", "")
		if token == "" {
			return module.GroupRoutes{}
		}
		var alerts []AlertChat
		for alert, id := range module.ParseAlertMap(env.String("TELEGRAM_CHAT_IDS", "")) {
			alerts = append(alerts, AlertChat{Alert: alert, ChatID: id})
		}
		return routesFor(token, env.String("TELEGRAM_CHAT_ID", ""), alerts)
	},
	Message: func(title, body string) any { return chatMessage(title, body) },
}

func chatMessage(title, body string) telegramplugin.Message {
	return telegramplugin.Message{Title: title, Text: body}
}

// chatSection is the chats' form on Settings.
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
