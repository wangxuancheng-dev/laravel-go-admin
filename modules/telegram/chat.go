package telegram

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/inertia"
	"go.laravel.com/notification"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/module"
	"app/internal/tenancy"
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
		rule.Field(&a.Alert, rule.Required, rule.Max(100)),
		rule.Field(&a.ChatID, rule.Max(40), rule.Func(validChatID)),
	)
}

func alertKey(alert string) string { return KeyChatID + "." + alert }

func loadChat(ctx context.Context, scope module.Scope) (Chat, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Chat{}, err
	}
	chat := Chat{ChatID: values[KeyChatID], HasToken: values[KeyBotToken] != "", Alerts: []AlertChat{}}
	for _, alert := range module.GroupAlerts(scope) {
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

// loadRoutes returns where the bot posts each alert for scope: no route at
// all until a token and a chat are saved.
func loadRoutes(ctx context.Context, scope module.Scope) (module.GroupRoutes, error) {
	chat, err := loadChat(ctx, scope)
	if err != nil || !chat.HasToken || len(chat.chats()) == 0 {
		return module.GroupRoutes{}, err
	}
	token, err := loadToken(ctx)
	if err != nil {
		return module.GroupRoutes{}, err
	}
	return routesFor(token, chat.ChatID, chat.Alerts), nil
}

func workspaceRoutes(ctx context.Context) (module.GroupRoutes, error) {
	return loadRoutes(ctx, module.Tenant)
}

func operatorRoutes(ctx context.Context) (module.GroupRoutes, error) {
	return loadRoutes(ctx, module.Platform)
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

func saveChat(ctx context.Context, form *ChatForm, scope module.Scope) error {
	values := map[string]string{KeyChatID: form.ChatID}
	known := module.GroupAlerts(scope)
	for _, alert := range known {
		values[alertKey(alert)] = ""
	}
	for _, a := range form.Alerts {
		if !slices.Contains(known, a.Alert) {
			continue
		}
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
	scope := tenancy.ScopeOf(r)
	before, err := loadChat(r, scope)
	if err != nil {
		return web.Fail(err)
	}
	if len(form.chat().chats()) > 0 && form.Token == "" && !before.HasToken {
		return web.Fail(&web.InputError{Fields: validation.Errors{{Field: "token", Messages: []string{"Enter the bot token."}}}})
	}
	if err := saveChat(r, &form, scope); err != nil {
		return web.Fail(err)
	}
	after, err := loadChat(r, scope)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, chatChanges(before), chatChanges(after))
	inertia.Flash(r, "status", "Telegram chat saved.")
	return redirectSettings(r)
}

// StoreChatTest posts a test message to every saved chat, so a chat the bot
// wasn't added to shows up now rather than when an alert is lost.
func StoreChatTest(r *web.Request) *web.Response {
	routes, err := loadRoutes(r, tenancy.ScopeOf(r))
	if err != nil {
		return web.Fail(err)
	}
	chats := routes.All()
	if len(chats) == 0 {
		inertia.Flash(r, "error", "Save a Telegram chat first.")
		return redirectSettings(r)
	}
	site, _ := settings.Get(r, settings.KeySiteName, "")
	notice := notifications.GroupNotice{Message: chatMessage("Test message", strings.TrimSpace(site+" can post to this chat."))}
	for _, route := range chats {
		if err := notification.Send(r, notice, notification.Routes{telegramplugin.ChannelName: route}); err != nil {
			id := route.(telegramplugin.Route).ChatID
			i18n.FlashText(r, "error", i18n.En("telegram.message_refused", "chat", id, "detail", err.Error()))
			return redirectSettings(r)
		}
	}
	inertia.Flash(r, "status", "Test message sent.")
	return redirectSettings(r)
}

func redirectSettings(r *web.Request) *web.Response {
	if tenancy.ScopeOf(r) == module.Platform {
		return web.RedirectRoute("platform.settings.edit")
	}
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
// alerts to the operators' chats from platform Settings.
var chatChannel = module.GroupChannel{
	Channel:   telegramplugin.ChannelName,
	Workspace: workspaceRoutes,
	Operators: operatorRoutes,
	Message:   func(title, body string) any { return chatMessage(title, body) },
}

func chatMessage(title, body string) telegramplugin.Message {
	return telegramplugin.Message{Title: title, Text: body}
}

func chatSectionFor(scope module.Scope) module.Section {
	return module.Section{
		Page:  "settings",
		Label: "Telegram",
		Props: func(r *web.Request) (any, error) {
			chat, err := loadChat(r, scope)
			if err != nil {
				return nil, err
			}
			return map[string]any{"chat": chat}, nil
		},
	}
}

var chatSection = chatSectionFor(module.Tenant)
var platformChatSection = chatSectionFor(module.Platform)
