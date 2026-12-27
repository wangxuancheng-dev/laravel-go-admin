package support

import (
	"context"
	"errors"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
	"app/internal/queryutil"
	"app/modules/privacy"
)

// MessageView is a message as a page shows it: Translation is its Body in
// the reader's language, empty until translated or when none is needed.
type MessageView struct {
	ID          int64  `json:"id"`
	Sender      string `json:"sender"`
	Body        string `json:"body"`
	Translation string `json:"translation"`
	// AttachmentName is set when the message carries an image, which the
	// page loads from its own files route.
	AttachmentName *string        `json:"attachment_name"`
	AttachmentType *string        `json:"attachment_type"`
	ReplyTo        *Quote         `json:"reply_to,omitempty"`
	Reactions      []ReactionView `json:"reactions,omitempty"`
	Recalled       bool           `json:"recalled"`
	Edited         bool           `json:"edited"`
	// UserID is the agent who wrote it, for agents only.
	UserID    *int64    `json:"user_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Quote is the message a reply quotes, cut short, in the reader's language.
type Quote struct {
	ID             int64   `json:"id"`
	Sender         string  `json:"sender"`
	Body           string  `json:"body"`
	AttachmentName *string `json:"attachment_name"`
	AttachmentType *string `json:"attachment_type"`
	Recalled       bool    `json:"recalled"`
}

// ThreadView is a conversation with its messages.
type ThreadView struct {
	Conversation
	Messages []MessageView `json:"messages"`
	// QueuePosition is the visitor's place among chats waiting for an
	// agent, 1 being next; 0 once an agent has it.
	QueuePosition int `json:"queue_position"`
	// HasOlder tells the page there are messages before the first it has.
	HasOlder bool `json:"has_older"`
	// RecallMinutes is how long its writers may take a message back; 0 never.
	RecallMinutes int `json:"recall_minutes"`
	// EditMinutes is how long its writers may change a message's words.
	EditMinutes int `json:"edit_minutes"`
	// Channel is the public channel the visitor hears the agent typing on.
	Channel string `json:"channel,omitempty"`
}

// pageSize is how many messages a chat opens with, and how many more each
// scroll back through its history loads.
const pageSize = 50

// thread is c with its latest messages in language; internal notes only
// for agents.
func thread(ctx context.Context, c Conversation, language string, notes bool) (ThreadView, error) {
	messages, older, err := messagePage(ctx, c, language, notes, HistoryQuery{})
	if err != nil {
		return ThreadView{}, err
	}
	s, err := loadSettings(ctx)
	return ThreadView{Conversation: c, Messages: messages, HasOlder: older, RecallMinutes: s.RecallMinutes, EditMinutes: s.EditMinutes}, err
}

// messagePage is the pageSize latest messages of c that page asks for,
// oldest first, and whether there are earlier ones.
func messagePage(ctx context.Context, c Conversation, language string, notes bool, page HistoryQuery) ([]MessageView, bool, error) {
	reader := visitorReactor
	if notes {
		reader = agentReactor(authz.User(ctx).ID)
	}
	q := model.Query[Message]().Where("conversation_id", "=", c.ID).WhereNotExists(hiddenBy(reader))
	if page.Before > 0 {
		q = q.WhereLt("id", page.Before)
	}
	if !notes {
		q = q.WhereNe("sender", FromNote)
	}
	if page.Q != "" {
		// The reader may know a message only by its translation into their language.
		translated := db.Table("support_translations").
			WhereColumn("support_translations.message_id", "=", "support_messages.id").
			WhereEq("language", language).WhereContains("body", page.Q)
		q = q.WhereIn("sender", []string{FromVisitor, FromAgent, FromNote}).
			WhereGroup(func(b *model.Builder[Message]) *model.Builder[Message] {
				return b.WhereContains("body", page.Q).
					OrWhereGroup(func(b *model.Builder[Message]) *model.Builder[Message] { return b.WhereExists(translated) })
			})
	}
	messages, err := q.OrderByDesc("id").Limit(pageSize + 1).Get(ctx)
	if err != nil {
		return nil, false, err
	}
	older := len(messages) > pageSize
	messages = messages[:min(len(messages), pageSize)]
	slices.Reverse(messages)
	translated, err := translations(ctx, messages, language)
	if err != nil {
		return nil, false, err
	}
	quoted, err := quotes(ctx, messages, language, notes, reader)
	if err != nil {
		return nil, false, err
	}
	reactions, err := reactionsFor(ctx, messages, reader)
	if err != nil {
		return nil, false, err
	}
	views := make([]MessageView, len(messages))
	for i, m := range messages {
		body := m.Body
		if m.Sender == FromSystem {
			var line i18n.Text
			if err := line.Scan(body); err != nil {
				return nil, false, err
			}
			body = line.In(ctx)
		}
		views[i] = MessageView{
			ID: m.ID, Sender: m.Sender, Body: body, Translation: translated[m.ID],
			AttachmentName: m.AttachmentName, AttachmentType: m.AttachmentType, Recalled: m.RecalledAt != nil, Edited: m.EditedAt != nil, CreatedAt: m.CreatedAt,
		}
		if notes {
			views[i].UserID = m.UserID
		}
		if m.RecalledAt == nil {
			views[i].Reactions = reactions[m.ID]
		}
		if m.ReplyToID != nil {
			if q, ok := quoted[*m.ReplyToID]; ok {
				views[i].ReplyTo = &q
			}
		}
	}
	return views, older, nil
}

// quotes are the messages that messages quote, by id; a reader without
// notes gets none of the notes, and nobody those they hid.
func quotes(ctx context.Context, messages []Message, language string, notes bool, reader string) (map[int64]Quote, error) {
	out := map[int64]Quote{}
	var ids []int64
	for _, m := range messages {
		if m.ReplyToID != nil {
			ids = append(ids, *m.ReplyToID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	q := model.Query[Message]().WhereIn("id", ids).WhereNotExists(hiddenBy(reader))
	if !notes {
		q = q.WhereNe("sender", FromNote)
	}
	found, err := q.Get(ctx)
	if err != nil {
		return nil, err
	}
	translated, err := translations(ctx, found, language)
	if err != nil {
		return nil, err
	}
	for _, m := range found {
		body := m.Body
		if translated[m.ID] != "" {
			body = translated[m.ID]
		}
		out[m.ID] = Quote{ID: m.ID, Sender: m.Sender, Body: str.Limit(body, 140), AttachmentName: m.AttachmentName, AttachmentType: m.AttachmentType, Recalled: m.RecalledAt != nil}
	}
	return out, nil
}

// visitorThread is c as the visitor sees it, marking them online; nil
// without a chat.
func visitorThread(ctx context.Context, c *Conversation) (*ThreadView, error) {
	if c == nil {
		return nil, nil
	}
	if err := markVisitorOnline(ctx, c.ID); err != nil {
		return nil, err
	}
	if err := markRead(ctx, *c, "visitor_read_at", FromAgent, FromBot); err != nil {
		return nil, err
	}
	v, err := thread(ctx, *c, c.VisitorLanguage, false)
	if err != nil {
		return nil, err
	}
	v.Agent = nil
	v.Channel = chatChannel(ctx, c.ID).Name()
	if c.Status == StatusOpen && c.AgentID == nil {
		ahead, err := model.Query[Conversation]().WhereEq("status", StatusOpen).WhereNull("agent_id").
			WhereLe("id", c.ID).Count(ctx)
		if err != nil {
			return nil, err
		}
		v.QueuePosition = int(ahead)
	}
	return &v, nil
}

// markRead records in column that a side has seen c up to the latest
// message the other side wrote with senders, telling the other side when
// that is news.
func markRead(ctx context.Context, c Conversation, column string, senders ...string) error {
	latest, err := model.Query[Message]().WhereEq("conversation_id", c.ID).WhereIn("sender", senders).
		OrderByDesc("id").Limit(1).Get(ctx)
	if err != nil || len(latest) == 0 {
		return err
	}
	seen := latest[0].CreatedAt
	changed, err := db.Table("support_conversations").WhereEq("id", c.ID).
		WhereGroup(func(q *db.Query) *db.Query { return q.WhereNull(column).OrWhere(column, "<", seen) }).
		Update(ctx, db.Values{column: date.Now(ctx)})
	if err != nil || changed == 0 {
		return err
	}
	return announce(ctx, c.ID)
}

// Index is the agents' desk: every open chat. Each load marks the agent
// online, and the page reloads every few seconds while open.
func Index(r *web.Request) *web.Response {
	return desk(r, nil, nil)
}

// Show is the desk with one chat open, its messages in the agent's language.
func Show(r *web.Request) *web.Response {
	c, err := withPeople(r).FromRoute(r, "conversation")
	if err != nil {
		return web.Fail(err)
	}
	if c.AgentID != nil && *c.AgentID == authz.User(r).ID {
		if err := markRead(r, c, "agent_read_at", FromVisitor); err != nil {
			return web.Fail(err)
		}
	}
	view, err := thread(r, c, agentLanguage(r, authz.User(r).ID), true)
	if err != nil {
		return web.Fail(err)
	}
	about, err := visitorAbout(r, c)
	if err != nil {
		return web.Fail(err)
	}
	return desk(r, &view, about)
}

// The desk's tabs: the agent's own open chats, those waiting for anyone,
// every open chat, and those that ended.
const (
	TabMine    = "mine"
	TabQueue   = "queue"
	TabOpen    = "open"
	TabHistory = "history"
)

// DeskFilter is the desk's tab, narrowed by Q (the visitor's name, email or
// anything said) and the agent holding the chat.
type DeskFilter struct {
	Tab   string `json:"tab"`
	Q     string `json:"q"`
	Agent int64  `json:"agent"`
	Tag   string `json:"tag"`
}

func (f DeskFilter) Query(ctx context.Context) *model.Builder[Conversation] {
	q := tabQuery(ctx, f.Tab).WhereEqIf(f.Agent > 0, "agent_id", f.Agent).WhereEqIf(f.Tag != "", "tag", f.Tag)
	if f.Q != "" {
		said := db.Table("support_messages").
			WhereColumn("support_messages.conversation_id", "=", "support_conversations.id").
			WhereIn("sender", []string{FromVisitor, FromAgent}).WhereContains("body", f.Q).
			WhereNotExists(hiddenBy(agentReactor(authz.User(ctx).ID)))
		q = q.WhereGroup(func(b *model.Builder[Conversation]) *model.Builder[Conversation] {
			return b.WhereContains("visitor_name", f.Q).
				OrWhereGroup(func(b *model.Builder[Conversation]) *model.Builder[Conversation] {
					if privacy.For(ctx).Email {
						// Part of an email would spell out the masked rest.
						return b.WhereLike("visitor_email", queryutil.EscapeLike(f.Q), false)
					}
					return b.WhereContains("visitor_email", f.Q)
				}).
				OrWhereGroup(func(b *model.Builder[Conversation]) *model.Builder[Conversation] { return b.WhereExists(said) })
		})
	}
	if f.Tab == TabHistory {
		return q.OrderByDesc("last_message_at")
	}
	// Chats awaiting a reply come first, the longest waiting at the top.
	return q.OrderByRaw("case when awaiting_since is null then 1 else 0 end").
		OrderBy("awaiting_since").OrderByDesc("last_message_at")
}

func tabQuery(ctx context.Context, tab string) *model.Builder[Conversation] {
	q := withPeople(ctx)
	switch tab {
	case TabHistory:
		return q.WhereEq("status", StatusClosed)
	case TabOpen:
		return q.WhereEq("status", StatusOpen)
	case TabQueue:
		return q.WhereEq("status", StatusOpen).WhereNull("agent_id")
	default:
		return q.WhereEq("status", StatusOpen).WhereEq("agent_id", authz.User(ctx).ID)
	}
}

// tabCounts is how many chats each open tab holds, and how many of the
// agent's own await their reply.
func tabCounts(ctx context.Context) (map[string]int, error) {
	counts := map[string]int{}
	for _, tab := range []string{TabMine, TabQueue, TabOpen} {
		n, err := tabQuery(ctx, tab).Count(ctx)
		if err != nil {
			return nil, err
		}
		counts[tab] = n
	}
	n, err := tabQuery(ctx, TabMine).WhereNotNull("awaiting_since").Count(ctx)
	counts["awaiting"] = n
	return counts, err
}

// latestAsk is the id of the newest visitor message in the open chats the
// reader hears about: the queue, and their own while they take chats. The
// desk alerts each time it grows.
func latestAsk(ctx context.Context, me int64, agent bool) (int64, error) {
	chats := db.Table("support_conversations").Select("id").WhereEq("status", StatusOpen).
		WhereGroup(func(q *db.Query) *db.Query {
			q = q.WhereNull("agent_id")
			if agent {
				q = q.OrWhereEq("agent_id", me)
			}
			return q
		})
	ids, err := model.Query[Message]().WhereEq("sender", FromVisitor).WhereIn("conversation_id", chats).
		OrderByDesc("id").Limit(1).Pluck[int64](ctx, "id")
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	return ids[0], nil
}

func desk(r *web.Request, selected *ThreadView, about *About) *web.Response {
	me := authz.User(r)
	if err := markOnline(r, me.ID); err != nil {
		return web.Fail(err)
	}
	s, err := loadSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := drain(r, s); err != nil {
		return web.Fail(err)
	}
	filter, err := r.Query[DeskFilter]()
	if err != nil {
		return web.Fail(err)
	}
	if filter.Tab == "" {
		filter.Tab = TabOpen
		if slices.Contains(s.Agents, me.ID) {
			filter.Tab = TabMine
		}
	}
	// shortcut: the first 200 matches, no paging; page it once a desk keeps more.
	list, err := filter.Query(r).Limit(200).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	counts, err := tabCounts(r)
	if err != nil {
		return web.Fail(err)
	}
	status, err := agentStatus(r, me.ID)
	if err != nil {
		return web.Fail(err)
	}
	everyone, err := agents(r)
	if err != nil {
		return web.Fail(err)
	}
	replies, err := model.Query[QuickReply]().OrderBy("title").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	said, err := previews(r, list, agentLanguage(r, me.ID))
	if err != nil {
		return web.Fail(err)
	}
	isAgent := slices.Contains(s.Agents, me.ID)
	latest, err := latestAsk(r, me.ID, isAgent)
	if err != nil {
		return web.Fail(err)
	}
	problem, err := currentProblem(r, s)
	if err != nil {
		return web.Fail(err)
	}
	maskPeople(privacy.For(r), list, selected, about)
	desk := deskChannel(r)
	return inertia.Render("admin/support/Index", inertia.Props{
		"latest_ask":    liveOn(latest, desk),
		"previews":      liveOn(said, desk),
		"quick_replies": replies,
		"conversations": liveOn(list, desk),
		"conversation":  liveOn(selected, desk),
		"counts":        counts,
		"about":         about,
		"agents":        everyone,
		"me":            me.ID,
		"desk_channel":  desk.Name(),
		"is_agent":      isAgent,
		"my_status":     status,
		"filter":        filter,
		"can_manage":    authz.Can(r, replyPermission(r)),
		"tags":          s.Tags,
		"can_translate": s.AIProvider != "",
		// Those made in the background fail unseen otherwise.
		"translation_problem": problem,
		"language":            agentLanguage(r, me.ID),
	})
}

// previews is the last thing the visitor or an agent said in each chat of
// list that the reader kept, by chat id, in language when it was translated.
func previews(ctx context.Context, list []Conversation, language string) (map[int64]string, error) {
	out := map[int64]string{}
	if len(list) == 0 {
		return out, nil
	}
	ids := make([]int64, len(list))
	for i, c := range list {
		ids[i] = c.ID
	}
	latest := db.Table("support_messages").SelectRaw("MAX(id)").WhereIn("conversation_id", ids).
		WhereIn("sender", []string{FromVisitor, FromAgent}).WhereNull("recalled_at").
		WhereNotExists(hiddenBy(agentReactor(authz.User(ctx).ID))).GroupBy("conversation_id")
	messages, err := model.Query[Message]().WhereIn("id", latest).Get(ctx)
	if err != nil {
		return nil, err
	}
	translated, err := translations(ctx, messages, language)
	if err != nil {
		return nil, err
	}
	for _, m := range messages {
		switch {
		case translated[m.ID] != "":
			out[m.ConversationID] = translated[m.ID]
		case m.Body != "":
			out[m.ConversationID] = m.Body
		case m.AttachmentName != nil:
			out[m.ConversationID] = "📎 " + *m.AttachmentName
		}
	}
	return out, nil
}

// ReplyForm is a message in an open chat: text, an image, or both.
type ReplyForm struct {
	Body string      `json:"body"`
	File *web.Upload `json:"file"`
	// Note keeps the message among agents (desk only).
	Note bool `json:"note"`
	// ReplyTo is the message of the chat it quotes.
	ReplyTo int64 `json:"reply_to"`
	// Translation is the reply in Language as the agent checked it, for the
	// visitor to read (desk only).
	Translation string `json:"translation"`
	Language    string `json:"language"`
}

func (f *ReplyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body, rule.When(f.File == nil, rule.Required), rule.Max(2000)),
		rule.Field(&f.File, rule.File, rule.Max(maxFileKB), rule.Mimes(fileTypes...)),
		rule.Field(&f.ReplyTo, rule.Min(0)),
		rule.Field(&f.Translation, rule.Max(5000)),
		rule.Field(&f.Language, rule.When(f.Translation != "", rule.Required), rule.Regex(languagePattern)),
	)
}

// draft is form as a message from sender (and agent userID) in c, its
// image stored.
func (f *ReplyForm) draft(ctx context.Context, c Conversation, sender string, userID *int64) (Message, error) {
	m := Message{Sender: sender, UserID: userID, Body: f.Body}
	if f.ReplyTo > 0 {
		// Only a note may quote a note, so a reply never carries one to the visitor.
		quotable := []string{FromVisitor, FromAgent, FromBot}
		if sender == FromNote {
			quotable = append(quotable, FromNote)
		}
		ok, err := model.Query[Message]().WhereEq("id", f.ReplyTo).WhereEq("conversation_id", c.ID).
			WhereIn("sender", quotable).WhereNull("recalled_at").Exists(ctx)
		if err != nil {
			return m, err
		}
		if !ok {
			return m, &web.InputError{Fields: validation.Errors{{Field: "body", Messages: []string{"Quote a message from this chat."}}}}
		}
		m.ReplyToID = &f.ReplyTo
	}
	return m, attach(ctx, c, &m, f.File)
}

// MessageStore sends an agent's reply. A waiting chat becomes theirs; one
// another agent holds must be handed over first.
func MessageStore(r *web.Request) *web.Response {
	form, err := r.Validate[ReplyForm]()
	if err != nil {
		return web.Fail(err)
	}
	c, stop := findOpen(r)
	if stop != nil {
		return stop
	}
	me := authz.User(r).ID
	if form.Note {
		return note(r, c, form, me)
	}
	switch {
	case c.AgentID == nil:
		err = assign(r, &c, me, me)
	case *c.AgentID != me:
		err = errTaken
	}
	if errors.Is(err, errTaken) {
		return i18n.InvalidText(r, "body", i18n.TextOf(err))
	}
	if err != nil {
		return web.Fail(err)
	}
	m, err := form.draft(r, c, FromAgent, &me)
	if err != nil {
		return web.Fail(err)
	}
	if form.Translation != "" && form.Body != "" {
		err = sendTranslated(r, c, m, form.Translation, form.Language)
	} else {
		_, err = post(r, c, m)
	}
	if err != nil {
		return web.Fail(err)
	}
	return backTo(r, c)
}

// note adds an internal note: any agent may, without taking the chat.
func note(r *web.Request, c Conversation, form ReplyForm, me int64) *web.Response {
	m, err := form.draft(r, c, FromNote, &me)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := post(r, c, m); err != nil {
		return web.Fail(err)
	}
	return backTo(r, c)
}

// HandoverForm passes a chat to AgentID, with an optional Note to them.
type HandoverForm struct {
	AgentID int64  `json:"agent_id"`
	Note    string `json:"note"`
}

func (f *HandoverForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.AgentID, rule.Required, rule.Func(f.isAgent)),
		rule.Field(&f.Note, rule.Max(2000)),
	)
}

// isAgent takes an agent Settings name, or the one asking: someone
// overseeing the desk may take a chat over themselves.
func (f *HandoverForm) isAgent(ctx context.Context, field validation.Field) error {
	if me := authz.User(ctx); me != nil && me.ID == f.AgentID {
		return nil
	}
	all, err := agents(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(all, func(a Agent) bool { return a.ID == f.AgentID }) {
		return nil
	}
	return field.Fail("Choose someone who answers support chats.")
}

// AgentUpdate hands a chat to another agent, or to the one asking.
func AgentUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[HandoverForm]()
	if err != nil {
		return web.Fail(err)
	}
	c, stop := findOpen(r)
	if stop != nil {
		return stop
	}
	if c.AgentID == nil || *c.AgentID != form.AgentID {
		err := assign(r, &c, form.AgentID, authz.User(r).ID)
		if errors.Is(err, errTaken) {
			i18n.FlashText(r, "error", i18n.TextOf(err))
			return backTo(r, c)
		}
		if err != nil {
			return web.Fail(err)
		}
	}
	if form.Note != "" {
		me := authz.User(r).ID
		if _, err := post(r, c, Message{Sender: FromNote, UserID: &me, Body: form.Note}); err != nil {
			return web.Fail(err)
		}
	}
	i18n.Flash(r, "status", "Chat handed over.")
	return backTo(r, c)
}

// Destroy ends a chat; the visitor can then start a new one.
func Destroy(r *web.Request) *web.Response {
	c, stop := findOpen(r)
	if stop != nil {
		return stop
	}
	if err := closeConversation(r, &c, i18n.Key(":name ended the chat.", "name", authz.User(r).Name)); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Chat ended.")
	return web.RedirectRoute(routeName(r, "support.chats.index"))
}

// findOpen loads the route's chat, or the response refusing it: a chat that
// ended takes no more replies or changes.
func findOpen(r *web.Request) (Conversation, *web.Response) {
	c, err := model.Query[Conversation]().FromRoute(r, "conversation")
	if err != nil {
		return c, web.Fail(err)
	}
	if c.Status != StatusOpen {
		i18n.Flash(r, "error", "This chat has ended.")
		return c, backTo(r, c)
	}
	return c, nil
}

func backTo(ctx context.Context, c Conversation) *web.Response {
	return web.RedirectRoute(routeName(ctx, "support.chats.show"), c.ID)
}

// withPeople loads each chat's agent and, on the platform, the tenant whose
// user started it: a tenant's database has no tenants.
func withPeople(ctx context.Context) *model.Builder[Conversation] {
	q := model.Query[Conversation]().With("agent")
	if onPlatform(ctx) {
		q = q.With("tenant")
	}
	return q
}
