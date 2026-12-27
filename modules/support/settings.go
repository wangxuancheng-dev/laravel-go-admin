package support

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/clocktz"
	"app/internal/features"
	"app/internal/i18n"
	"app/internal/quota"
	"app/internal/tenancy"
	"app/modules/settings"
	"app/oplog"
)

const (
	keyMode      = "support_mode"
	keyStrategy  = "support_strategy"
	keyLinks     = "support_links"
	keyAIModel   = "support_ai_model"
	keyAIBaseURL = "support_ai_base_url"
	// keyAIKeyID is the key's ID where a service signs with a pair, such as
	// Tencent's SecretId; the secret half is keyAIKey.
	keyAIKeyID = "support_ai_key_id"
	// keyAIKey holds the provider's API key encrypted with APP_KEY.
	keyAIKey      = "support_ai_key"
	keyAIProvider = "support_ai_provider"
	// keyAIVisitors translates every visitor message as it arrives; unset it
	// doesn't, since each one costs and a visitor may send any number.
	keyAIVisitors = "support_ai_visitors"
	// keyAIReplies translates every agent's reply; unset it does, so a
	// visitor is never left with one they can't read.
	keyAIReplies = "support_ai_replies"
	// keyAgents lists, as JSON user ids, the accounts new chats go to.
	keyAgents = "support_agents"
	// keyCapacity caps each agent's open chats; 0 leaves it open.
	keyCapacity = "support_capacity"
	// keyIdleMinutes ends chats quiet that long; 0 never does.
	keyIdleMinutes = "support_idle_minutes"
	// keyReassignMinutes hands an unanswered chat to another agent after
	// that long; 0 never does.
	keyReassignMinutes = "support_reassign_minutes"
	// keyWelcome greets every new chat; keyGreeting is said for each agent
	// who joins one, :name standing for theirs.
	keyWelcome  = "support_welcome"
	keyGreeting = "support_greeting"
	// keyFileDays deletes a chat's files that many days after it ends; 0
	// keeps them.
	keyFileDays = "support_file_days"
	// keyChatDays deletes a chat, messages and files, that many days after
	// it ends; 0 keeps it.
	keyChatDays = "support_chat_days"
	// keyTags lists, as JSON, the categories agents may file a chat under.
	keyTags = "support_tags"
	// keyRecallMinutes is how long after sending a message its writer may
	// take it back; 0 never, unset defaultRecallMinutes.
	keyRecallMinutes = "support_recall_minutes"
	// keyEditMinutes is how long after sending a message its writer may
	// change its words; 0 never, unset defaultEditMinutes.
	keyEditMinutes = "support_edit_minutes"
	// keyHours holds the business hours, as JSON.
	keyHours = "support_hours"
)

const (
	ModeOff   = "off"
	ModeOwn   = "own"
	ModeLinks = "links"

	StrategyRandom   = "random"
	StrategySequence = "sequence"
	// StrategyLeast gives a chat to the agent holding the fewest; links,
	// which hold nothing, are then taken at random.
	StrategyLeast = "least"

	ProviderCompatible = "openai_compatible"
)

// providers are the AI providers ctx's console may translate with. Tenants
// don't get the OpenAI-compatible one: its base URL would let a tenant make
// the server call any address, its own network included.
func providers(ctx context.Context) []string {
	if onPlatform(ctx) {
		return []string{"anthropic", "openai", "gemini", ProviderCompatible, ProviderDeepL, ProviderTencent}
	}
	return []string{"anthropic", "openai", "gemini", ProviderDeepL, ProviderTencent}
}

// Link is an outside support page, such as a WeCom or WhatsApp chat link.
type Link struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	// Offline links are kept but given to no one.
	Offline bool `json:"offline"`
}

// onlineLinks are the links visitors may be sent to.
func (s Settings) onlineLinks() []Link {
	var online []Link
	for _, l := range s.Links {
		if !l.Offline {
			online = append(online, l)
		}
	}
	return online
}

func (l *Link) Rules() validation.Rules {
	return validation.For(l,
		rule.Field(&l.Name, rule.Required, rule.Max(60)),
		rule.Field(&l.URL, rule.Required, rule.Max(500), rule.URL),
	)
}

// Settings are how /support answers visitors. Strategy picks the agent of
// a new chat, or the link a visitor is sent to. With no AIProvider, nothing
// is translated.
type Settings struct {
	Mode        string  `json:"mode"`
	Strategy    string  `json:"strategy"`
	Links       []Link  `json:"links"`
	AIProvider  string  `json:"ai_provider"`
	AIVisitors  bool    `json:"ai_visitors"`
	AIReplies   bool    `json:"ai_replies"`
	AIModel     string  `json:"ai_model"`
	AIBaseURL   string  `json:"ai_base_url"`
	AIKeyID     string  `json:"ai_key_id"`
	HasAIKey    bool    `json:"has_ai_key"`
	Agents      []int64 `json:"agents"`
	Capacity    int     `json:"capacity"`
	IdleMinutes int     `json:"idle_minutes"`
	Hours       Hours   `json:"hours"`
	// ReassignMinutes is how long a visitor waits on an agent before the
	// chat goes to another.
	ReassignMinutes int      `json:"reassign_minutes"`
	Welcome         string   `json:"welcome"`
	Greeting        string   `json:"greeting"`
	FileDays        int      `json:"file_days"`
	ChatDays        int      `json:"chat_days"`
	RecallMinutes   int      `json:"recall_minutes"`
	EditMinutes     int      `json:"edit_minutes"`
	Tags            []string `json:"tags"`
}

const (
	defaultRecallMinutes = 2
	defaultEditMinutes   = 5
)

// loadSettings is the Settings in force: a tenant whose plan lacks support
// chat has it off, one without AI translation translates nothing, and only
// as many agents as the plan allows take chats.
func loadSettings(ctx context.Context) (Settings, error) {
	s, err := storedSettings(ctx)
	if err != nil {
		return s, err
	}
	if !features.Enabled(ctx, Feature) {
		s.Mode = ModeOff
	}
	if !features.Enabled(ctx, FeatureAI) {
		s.AIProvider = ""
	}
	if most := quota.Current(ctx)[LimitAgents]; most > 0 && len(s.Agents) > most {
		s.Agents = s.Agents[:most]
	}
	return s, nil
}

// storedSettings is the Settings as saved, whatever the plan allows now.
func storedSettings(ctx context.Context) (Settings, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Settings{}, err
	}
	s := Settings{
		Mode:       values[keyMode],
		Strategy:   values[keyStrategy],
		Links:      []Link{},
		AIProvider: values[keyAIProvider],
		AIVisitors: values[keyAIVisitors] == "true",
		AIReplies:  values[keyAIReplies] != "false",
		AIModel:    values[keyAIModel],
		AIBaseURL:  values[keyAIBaseURL],
		AIKeyID:    values[keyAIKeyID],
		HasAIKey:   values[keyAIKey] != "",
		Agents:     []int64{},
		Tags:       []string{},
	}
	if s.Mode == "" {
		s.Mode = ModeOff
	}
	if s.Strategy == "" {
		s.Strategy = StrategyLeast
	}
	if raw := values[keyLinks]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &s.Links); err != nil {
			return Settings{}, err
		}
	}
	if raw := values[keyAgents]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &s.Agents); err != nil {
			return Settings{}, err
		}
	}
	if raw := values[keyTags]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &s.Tags); err != nil {
			return Settings{}, err
		}
	}
	if raw := values[keyHours]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &s.Hours); err != nil {
			return Settings{}, err
		}
	}
	s.Capacity, _ = strconv.Atoi(values[keyCapacity])
	s.IdleMinutes, _ = strconv.Atoi(values[keyIdleMinutes])
	s.ReassignMinutes, _ = strconv.Atoi(values[keyReassignMinutes])
	s.FileDays, _ = strconv.Atoi(values[keyFileDays])
	s.ChatDays, _ = strconv.Atoi(values[keyChatDays])
	s.RecallMinutes = minutesOr(values[keyRecallMinutes], defaultRecallMinutes)
	s.EditMinutes = minutesOr(values[keyEditMinutes], defaultEditMinutes)
	s.Welcome, s.Greeting = values[keyWelcome], values[keyGreeting]
	return s, nil
}

// minutesOr is a stored number of minutes, or fallback while unset.
func minutesOr(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	n, _ := strconv.Atoi(raw)
	return n
}

func (s Settings) changes() map[string]any {
	return map[string]any{
		keyMode: s.Mode, keyStrategy: s.Strategy, keyLinks: s.Links,
		keyAIProvider: s.AIProvider, keyAIVisitors: s.AIVisitors, keyAIReplies: s.AIReplies, keyAIModel: s.AIModel, keyAIBaseURL: s.AIBaseURL, keyAIKeyID: s.AIKeyID, "support_ai_key_set": s.HasAIKey, keyAgents: s.Agents,
		keyCapacity: s.Capacity, keyIdleMinutes: s.IdleMinutes, keyHours: s.Hours, keyReassignMinutes: s.ReassignMinutes,
		keyWelcome: s.Welcome, keyGreeting: s.Greeting, keyFileDays: s.FileDays, keyChatDays: s.ChatDays, keyTags: s.Tags, keyRecallMinutes: s.RecallMinutes, keyEditMinutes: s.EditMinutes,
	}
}

// translateFunc puts text into the language with BCP 47 tag language; ""
// when the service doesn't translate into it.
type translateFunc func(ctx context.Context, text, language string) (string, error)

// translator translates with the service Settings name, or ok false while
// none is set.
func translator(ctx context.Context) (translate translateFunc, ok bool, err error) {
	s, err := loadSettings(ctx)
	if err != nil || s.AIProvider == "" {
		return nil, false, err
	}
	key := ""
	if sealed, err := settings.Get(ctx, keyAIKey, ""); err != nil {
		return nil, false, err
	} else if sealed != "" {
		if key, err = crypt.DecryptString(ctx, sealed); err != nil {
			return nil, false, err
		}
	}
	var target ai.ProviderTarget
	switch s.AIProvider {
	case ProviderDeepL:
		return func(ctx context.Context, text, language string) (string, error) {
			return deepl(ctx, key, text, language)
		}, true, nil
	case ProviderTencent:
		return func(ctx context.Context, text, language string) (string, error) {
			return tencent(ctx, s.AIKeyID, key, text, language)
		}, true, nil
	case "anthropic":
		target = ai.Anthropic(key)
	case "openai":
		target = ai.OpenAI(key)
	case "gemini":
		target = ai.Gemini(key)
	default:
		target = ai.OpenAICompatible(s.AIBaseURL, key)
	}
	if s.AIModel != "" {
		target = target.WithModel(ai.ModelID(s.AIModel))
	}
	return func(ctx context.Context, text, language string) (string, error) {
		res, err := ai.Prompt(text).Instructions(fmt.Sprintf(instructions, language)).Provider(target).Timeout(time.Minute).Run(ctx)
		if err != nil {
			return "", err
		}
		return res.Text, nil
	}, true, nil
}

// SettingsForm leaves the saved API key alone when AIKey is empty, so the
// page never has to send it back.
type SettingsForm struct {
	Mode            string   `json:"mode"`
	Strategy        string   `json:"strategy"`
	Links           []Link   `json:"links"`
	AIProvider      string   `json:"ai_provider"`
	AIVisitors      bool     `json:"ai_visitors"`
	AIReplies       bool     `json:"ai_replies"`
	AIModel         string   `json:"ai_model"`
	AIBaseURL       string   `json:"ai_base_url"`
	AIKeyID         string   `json:"ai_key_id"`
	AIKey           string   `json:"ai_key"`
	Agents          []int64  `json:"agents"`
	Capacity        int      `json:"capacity"`
	IdleMinutes     int      `json:"idle_minutes"`
	Hours           Hours    `json:"hours"`
	ReassignMinutes int      `json:"reassign_minutes"`
	Welcome         string   `json:"welcome"`
	Greeting        string   `json:"greeting"`
	FileDays        int      `json:"file_days"`
	ChatDays        int      `json:"chat_days"`
	RecallMinutes   int      `json:"recall_minutes"`
	EditMinutes     int      `json:"edit_minutes"`
	Tags            []string `json:"tags"`
}

func (f *SettingsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Mode, rule.Required, rule.In(ModeOff, ModeOwn, ModeLinks)),
		rule.Field(&f.Strategy, rule.Required, rule.In(StrategyRandom, StrategySequence, StrategyLeast)),
		rule.Field(&f.Links, rule.When(f.Mode == ModeLinks, rule.Required), rule.Max(20)),
		rule.Field(&f.AIProvider, rule.Func(providerOffered)),
		rule.Field(&f.AIModel, rule.Max(100)),
		rule.Field(&f.AIBaseURL, rule.When(f.AIProvider == ProviderCompatible, rule.Required), rule.Max(500), rule.URL),
		rule.Field(&f.AIKeyID, rule.When(f.AIProvider == ProviderTencent, rule.Required), rule.Max(100)),
		rule.Field(&f.AIKey, rule.Max(500)),
		rule.Field(&f.Agents, rule.Max(200), rule.Func(f.agentsAreStaff), rule.Func(f.withinPlan)),
		rule.Field(&f.Capacity, rule.Min(0), rule.Max(100)),
		rule.Field(&f.IdleMinutes, rule.Min(0), rule.Max(7*24*60)),
		rule.Field(&f.ReassignMinutes, rule.Min(0), rule.Max(24*60)),
		rule.Field(&f.Welcome, rule.Max(500)),
		rule.Field(&f.Greeting, rule.Max(500)),
		rule.Field(&f.FileDays, rule.Min(0), rule.Max(3650)),
		rule.Field(&f.ChatDays, rule.Min(0), rule.Max(3650)),
		rule.Field(&f.Tags, rule.Max(30), rule.Distinct, rule.Each(rule.Required, rule.Max(30)).Label("category #:position")),
		rule.Field(&f.RecallMinutes, rule.Min(0), rule.Max(24*60)),
		rule.Field(&f.EditMinutes, rule.Min(0), rule.Max(24*60)),
		rule.Field(&f.Hours.Days, rule.When(f.Hours.Enabled, rule.Required), rule.Each(rule.Between(1, 7)).Label("day #:position")),
		rule.Field(&f.Hours.Start, rule.When(f.Hours.Enabled, rule.Required), rule.Regex(clockPattern)),
		rule.Field(&f.Hours.End, rule.When(f.Hours.Enabled, rule.Required), rule.Regex(clockPattern)),
	)
}

// agentsAreStaff refuses agent ids that aren't the console's live, enabled
// accounts.
func (f *SettingsForm) agentsAreStaff(ctx context.Context, field validation.Field) error {
	found, err := staff(ctx, f.Agents)
	if err != nil {
		return err
	}
	if len(found) != len(slices.Compact(slices.Sorted(slices.Values(f.Agents)))) {
		return field.Fail("Choose accounts of this console.")
	}
	return nil
}

// withinPlan refuses more agents than the tenant's plan allows.
func (f *SettingsForm) withinPlan(ctx context.Context, _ validation.Field) error {
	most := quota.Current(ctx)[LimitAgents]
	if most > 0 && len(f.Agents) > most {
		return &validation.Failure{Message: "Your plan allows up to :max agents.", Replace: map[string]string{"max": strconv.Itoa(most)}}
	}
	return nil
}

func providerOffered(ctx context.Context, field validation.Field) error {
	if !slices.Contains(providers(ctx), field.String()) {
		return field.Fail("Choose a translation provider from the list.")
	}
	return nil
}

// saveSettings forgets the saved key when the provider or its base URL
// changes without a new one, so a key is never sent somewhere it wasn't
// entered for.
func saveSettings(ctx context.Context, f *SettingsForm, before Settings) error {
	links, err := json.Marshal(f.Links)
	if err != nil {
		return err
	}
	agents, err := json.Marshal(f.Agents)
	if err != nil {
		return err
	}
	tags, err := json.Marshal(f.Tags)
	if err != nil {
		return err
	}
	hours, err := json.Marshal(f.Hours)
	if err != nil {
		return err
	}
	values := map[string]string{
		keyCapacity:        strconv.Itoa(f.Capacity),
		keyIdleMinutes:     strconv.Itoa(f.IdleMinutes),
		keyReassignMinutes: strconv.Itoa(f.ReassignMinutes),
		keyFileDays:        strconv.Itoa(f.FileDays),
		keyChatDays:        strconv.Itoa(f.ChatDays),
		keyTags:            string(tags),
		keyRecallMinutes:   strconv.Itoa(f.RecallMinutes),
		keyEditMinutes:     strconv.Itoa(f.EditMinutes),
		keyWelcome:         f.Welcome,
		keyGreeting:        f.Greeting,
		keyHours:           string(hours),
		keyMode:            f.Mode,
		keyStrategy:        f.Strategy,
		keyLinks:           string(links),
		keyAgents:          string(agents),
		keyAIProvider:      f.AIProvider,
		keyAIVisitors:      strconv.FormatBool(f.AIVisitors),
		keyAIReplies:       strconv.FormatBool(f.AIReplies),
		keyAIModel:         f.AIModel,
		keyAIBaseURL:       f.AIBaseURL,
		keyAIKeyID:         f.AIKeyID,
	}
	moved := f.AIProvider != before.AIProvider || (f.AIProvider == ProviderCompatible && f.AIBaseURL != before.AIBaseURL) ||
		(f.AIProvider == ProviderTencent && f.AIKeyID != before.AIKeyID)
	switch {
	case f.AIProvider == "":
		values[keyAIKey] = ""
		values[keyAIModel] = ""
		values[keyAIBaseURL] = ""
		values[keyAIKeyID] = ""
	case f.AIKey != "":
		sealed, err := crypt.EncryptString(ctx, f.AIKey)
		if err != nil {
			return err
		}
		values[keyAIKey] = sealed
	case moved:
		values[keyAIKey] = ""
	}
	if err := settings.PutMany(ctx, values); err != nil {
		return err
	}
	// What failed before may be what was just fixed.
	noteTranslation(ctx, nil)
	return nil
}

func SettingsUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[SettingsForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := storedSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	// A self-hosted OpenAI-compatible server may take no key.
	needsKey := form.AIProvider != "" && form.AIProvider != ProviderCompatible
	keyGone := !before.HasAIKey || before.AIProvider != form.AIProvider || (form.AIProvider == ProviderTencent && form.AIKeyID != before.AIKeyID)
	if needsKey && form.AIKey == "" && keyGone {
		return i18n.Invalid(r, "ai_key", "Enter the provider's API key.")
	}
	if err := saveSettings(r, &form, before); err != nil {
		return web.Fail(err)
	}
	after, err := storedSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, before.changes(), after.changes())
	i18n.Flash(r, "status", "Support settings saved.")
	return web.RedirectRoute(routeName(r, "support.settings.edit"))
}

// SettingsEdit is the console's support settings page, open to those who
// may see settings; only those who manage them save.
func SettingsEdit(r *web.Request) *web.Response {
	s, err := storedSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	widget := tenancy.VisitorURL(r, "/support/widget.js")
	// shortcut: every account is offered at once; page it if consoles grow past a few thousand.
	users, err := staff(r, nil)
	if err != nil {
		return web.Fail(err)
	}
	blocks, err := recentBlocks(r)
	if err != nil {
		return web.Fail(err)
	}
	accounts := make([]map[string]any, len(users))
	for i, u := range users {
		accounts[i] = map[string]any{"id": u.ID, "name": u.Name, "email": u.Email}
	}
	problem, err := currentProblem(r, s)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/support/Settings", inertia.Props{
		"translation_problem": problem,
		"support":             s, "providers": providers(r), "widget_url": widget, "accounts": accounts,
		"translation": features.Enabled(r, FeatureAI), "max_agents": quota.Current(r)[LimitAgents],
		"blocks": blocks,
	})
}

const clockPattern = `^([01][0-9]|2[0-3]):[0-5][0-9]$`

// Hours are when agents answer, on the workspace's clock: Days are ISO
// weekdays (1 Monday … 7 Sunday) and Start and End are HH:MM. An End at or
// before Start runs past midnight into the next day.
type Hours struct {
	Enabled bool   `json:"enabled"`
	Days    []int  `json:"days"`
	Start   string `json:"start"`
	End     string `json:"end"`
}

// Open reports whether now falls within h; always, while h is off.
func (h Hours) Open(now time.Time, loc *time.Location) bool {
	if !h.Enabled {
		return true
	}
	now = now.In(loc)
	at := now.Format("15:04")
	on := func(t time.Time) bool { return slices.Contains(h.Days, isoWeekday(t)) }
	if h.Start < h.End {
		return on(now) && at >= h.Start && at < h.End
	}
	return (on(now) && at >= h.Start) || (on(now.AddDate(0, 0, -1)) && at < h.End)
}

func isoWeekday(t time.Time) int {
	if t.Weekday() == time.Sunday {
		return 7
	}
	return int(t.Weekday())
}

// openNow reports whether ctx's console is within its business hours.
func openNow(ctx context.Context, s Settings) bool {
	tz, _ := settings.Get(ctx, settings.KeyDefaultTz, "UTC")
	return s.Hours.Open(date.Now(ctx), clocktz.Parse(tz).Location())
}

// countAgents is how many accounts the tenant has named to answer chats.
func countAgents(ctx context.Context) (int64, error) {
	s, err := storedSettings(ctx)
	return int64(len(s.Agents)), err
}
