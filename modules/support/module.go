// Package support is customer support chat, in both consoles. Visitors open
// /support on the platform host, or on a tenant's host to reach that tenant,
// and, as that console's Settings choose, either chat with its agents, each
// new chat going to one who is online at random or in turn, or are sent to
// one of the outside support links picked the same way. An agent can hand a
// chat to another agent. Messages are translated between the visitor's and
// the agent's languages by the AI provider set in Settings.
//
// A signed-in member of a tenant keeps their chats with it across devices,
// so support depends on the members module, and on orders to show agents a
// member's latest orders. Tenants' users reach the platform's agents from
// their own console (Help), where the chat is kept in the platform database
// and names the tenant and user.
package support

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/rate"
	"go.laravel.com/routing"

	"app/authz"
	"app/internal/features"
	"app/internal/module"
	"app/internal/tenancy"
)

// PermReply and PermTenantReply let someone oversee every chat on the desk,
// taking over and handing out chats; the agents new chats go to are the
// accounts Settings name.
const (
	PermReply       = "platform.support.reply"
	PermTenantReply = "support.reply"
	PermContact     = "support.contact"
	// Feature is the plan entitlement for a tenant's own support chat; the
	// platform's Help is open to every tenant.
	Feature = "support"
	// FeatureAI lets a tenant's support chat translate through AI.
	FeatureAI = "support_ai"
	// LimitAgents caps how many accounts a tenant names to answer chats.
	LimitAgents = "support_agents"
	// NotifyAssigned tells an agent a chat was handed to them.
	NotifyAssigned = "support.assigned"
)

var Module = module.Module{
	Name:     "support",
	Jobs:     []any{Translate{}},
	Schedule: scheduledTasks(),
	Features: []module.Feature{
		{Slug: Feature, Name: "Support chat", Tiers: []string{"pro", "enterprise"}},
		{Slug: FeatureAI, Name: "Support chat translation", Tiers: []string{"enterprise"}},
	},
	Limits: []module.Limit{
		{Slug: LimitAgents, Name: "Support agents", Tiers: map[string]int{"pro": 3}, Used: countAgents},
	},
	SharedPublic: publicRoutes,
	Share:        shareProps,
	Channels:     channels,
	Tenant: module.Console{
		Permissions: []module.Permission{
			{Slug: PermTenantReply, Name: "Manage support chats", Group: "Support"},
			{Slug: PermContact, Name: "Contact platform support", Group: "Support", Roles: []string{"editor"}},
		},
		Menus: []module.MenuItem{
			{Title: "Support", Href: "/support/chats", Icon: "Headset", When: canUseDesk, Feature: Feature, Section: "Customers", Order: 245},
			{Title: "Help", Href: "/help", Icon: "LifeBuoy", Permission: PermContact, Order: 930, When: tenancy.Enabled},
		},
		// The platform database gets these tables too: it carries both schemas.
		Migrations: []db.Migration{
			{Name: "2026_12_24_120000_create_support_conversations_table", Run: createConversationsTable},
			{Name: "2026_12_24_120100_create_support_messages_table", Run: createMessagesTable},
			{Name: "2026_12_24_120200_create_support_translations_table", Run: createTranslationsTable},
			{Name: "2026_12_24_120300_create_support_message_edits_table", Run: createMessageEditsTable},
			{Name: "2026_12_24_120400_create_support_message_reactions_table", Run: createMessageReactionsTable},
			{Name: "2026_12_24_120500_create_support_quick_replies_table", Run: createQuickRepliesTable},
			{Name: "2026_12_24_120600_create_support_blocks_table", Run: createBlocksTable},
			{Name: "2026_12_27_120000_create_support_message_hides_table", Run: createMessageHidesTable},
		},
		Routes:        tenantRoutes,
		Notifications: []string{NotifyAssigned, NotifyQueued, NotifyMessage, NotifyReplied},
	},
	Platform: module.Console{
		Permissions: []module.Permission{
			{Slug: PermReply, Name: "Manage support chats", Group: "Support"},
		},
		Menus: []module.MenuItem{
			{Title: "Support", Href: "/support/chats", Icon: "Headset", When: canUseDesk, Section: "Tenants", Order: 214},
		},
		Routes:        platformRoutes,
		Notifications: []string{NotifyAssigned, NotifyQueued, NotifyMessage},
	},
}

func platformRoutes(route *routing.Router) {
	deskRoutes(route, "platform.", PermReply)
}

func tenantRoutes(route *routing.Router) {
	deskRoutes(route, "", PermTenantReply)
	route.Middleware(authz.Permission{Slug: PermContact}).Group(func(route *routing.Router) {
		route.Get("/help", HelpShow).Name("support.help.show")
		route.Get("/help/files/{message}", HelpFileShow).Name("support.help.files.show")
		route.Get("/help/messages", HelpMessageIndex).Name("support.help.messages.index")
		route.Middleware(tenancy.ThrottlePerMinute(60, "support-typing")).
			Post("/help/typing", HelpTypingStore).Name("support.help.typing.store")
		route.Middleware(tenancy.ThrottlePerMinute(20, "support-help")).Group(func(route *routing.Router) {
			route.Post("/help", HelpStore).Name("support.help.store")
			route.Post("/help/messages", HelpMessageStore).Name("support.help.messages.store")
			route.Put("/help/messages/{message}", HelpMessageUpdate).Name("support.help.messages.update")
			route.Delete("/help/messages/{message}", HelpMessageDestroy).Name("support.help.messages.destroy")
			route.Post("/help/messages/{message}/reactions", HelpMessageReactionStore).Name("support.help.messages.reactions.store")
			route.Post("/help/messages/{message}/hides", HelpMessageHideStore).Name("support.help.messages.hides.store")
			route.Post("/help/rating", HelpRatingStore).Name("support.help.rating.store")
		})
	})
}

// deskRoutes registers a console's agents' desk, and the stats and support
// settings for those who run it, under its route name prefix.
func deskRoutes(route *routing.Router, name, manage string) {
	route = route.Middleware(features.Require{Flag: Feature})
	route.Middleware(deskAccess{}).Group(func(route *routing.Router) {
		route.Get("/support/chats", Index).Name(name + "support.chats.index")
		route.Put("/support/status", StatusUpdate).Name(name + "support.status.update")
		route.Get("/support/chats/{conversation}", Show).Name(name + "support.chats.show")
		route.Get("/support/chats/{conversation}/messages", MessageIndex).Name(name + "support.chats.messages.index")
		route.Post("/support/chats/{conversation}/messages", MessageStore).Name(name + "support.chats.messages.store")
		route.Get("/support/chats/{conversation}/messages/{message}/edits", MessageEditIndex).Name(name + "support.chats.messages.edits.index")
		route.Put("/support/chats/{conversation}/messages/{message}", MessageUpdate).Name(name + "support.chats.messages.update")
		route.Delete("/support/chats/{conversation}/messages/{message}", MessageDestroy).Name(name + "support.chats.messages.destroy")
		route.Post("/support/chats/{conversation}/messages/{message}/reactions", MessageReactionStore).Name(name + "support.chats.messages.reactions.store")
		route.Post("/support/chats/{conversation}/messages/{message}/hides", MessageHideStore).Name(name + "support.chats.messages.hides.store")
		route.Put("/support/chats/{conversation}/language", LanguageUpdate).Name(name + "support.chats.language.update")
		// Each call may cost the console a translation.
		route.Middleware(tenancy.ThrottlePerMinute(30, "support-translate")).Group(func(route *routing.Router) {
			route.Post("/support/chats/{conversation}/translations", TranslationStore).Name(name + "support.chats.translations.store")
			route.Post("/support/chats/{conversation}/messages/{message}/translations", MessageTranslationStore).Name(name + "support.chats.messages.translations.store")
		})
		route.Post("/support/chats/{conversation}/typing", TypingStore).Name(name + "support.chats.typing.store")
		route.Put("/support/chats/{conversation}/tag", TagUpdate).Name(name + "support.chats.tag.update")
		route.Put("/support/chats/{conversation}/agent", AgentUpdate).Name(name + "support.chats.agent.update")
		route.Delete("/support/chats/{conversation}", Destroy).Name(name + "support.chats.destroy")
		route.Post("/support/chats/{conversation}/block", BlockStore).Name(name + "support.chats.block.store")
		route.Get("/support/chats/{conversation}/files/{message}", FileShow).Name(name + "support.chats.files.show")
		route.Post("/support/replies", QuickReplyStore).Name(name + "support.replies.store")
		route.Put("/support/replies/{reply}", QuickReplyUpdate).Name(name + "support.replies.update")
		route.Delete("/support/replies/{reply}", QuickReplyDestroy).Name(name + "support.replies.destroy")
	})
	route.Middleware(authz.Permission{Slug: manage}).
		Get("/support/stats", StatsIndex).Name(name + "support.stats.index")
	route.Middleware(authz.Permission{Slug: "settings.view"}).
		Get("/support/settings", SettingsEdit).Name(name + "support.settings.edit")
	route.Middleware(authz.Permission{Slug: "settings.manage"}).Group(func(route *routing.Router) {
		route.Put("/support/settings", SettingsUpdate).Name(name + "support.settings.update")
		route.Middleware(tenancy.ThrottlePerMinute(10, "support-translate-test")).
			Post("/support/settings/translation-tests", TranslationTestStore).Name(name + "support.settings.translation-tests.store")
		route.Delete("/support/blocks/{block}", BlockDestroy).Name(name + "support.blocks.destroy")
	})
}

func publicRoutes(route *routing.Router) {
	route.Get("/support", VisitorShow).Name("public.support.show")
	route.Get("/support/files/{message}", VisitorFileShow).Name("public.support.files.show")
	route.Get("/support/messages", VisitorMessageIndex).Name("public.support.messages.index")
	route.Get("/support/widget.js", WidgetScript).Name("public.support.widget")
	route.Middleware(tenancy.ThrottlePerMinute(60, "support-typing")).
		Post("/support/typing", VisitorTypingStore).Name("public.support.typing.store")
	// An hourly cap too, so a script can't keep up a message every three seconds all day.
	visitorLimit := tenancy.Throttle{Throttle: tenancy.ThrottlePerMinute(20, "support-visitor").WithLimits(rate.PerHour(200))}
	route.Middleware(visitorLimit).Group(func(route *routing.Router) {
		route.Post("/support", VisitorStore).Name("public.support.store")
		route.Post("/support/messages", VisitorMessageStore).Name("public.support.messages.store")
		route.Put("/support/messages/{message}", VisitorMessageUpdate).Name("public.support.messages.update")
		route.Delete("/support/messages/{message}", VisitorMessageDestroy).Name("public.support.messages.destroy")
		route.Post("/support/messages/{message}/reactions", VisitorMessageReactionStore).Name("public.support.messages.reactions.store")
		route.Post("/support/messages/{message}/hides", VisitorMessageHideStore).Name("public.support.messages.hides.store")
		route.Post("/support/rating", VisitorRatingStore).Name("public.support.rating.store")
	})
}

// onPlatform reports whether ctx is the platform console, whose agents hold
// PermReply and whose routes are named "platform.…".
func onPlatform(ctx context.Context) bool {
	return tenancy.ScopeOf(ctx) == module.Platform
}

func replyPermission(ctx context.Context) string {
	if onPlatform(ctx) {
		return PermReply
	}
	return PermTenantReply
}

// routeName is a desk or settings route's name in ctx's console.
func routeName(ctx context.Context, name string) string {
	if onPlatform(ctx) {
		return "platform." + name
	}
	return name
}
