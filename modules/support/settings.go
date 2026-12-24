package support

import (
	"context"
	"encoding/json"
	"slices"

	"go.laravel.com/ai"
	"go.laravel.com/crypt"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/module"
	"app/modules/settings"
	"app/oplog"
)

const (
	keyMode      = "support_mode"
	keyStrategy  = "support_strategy"
	keyLinks     = "support_links"
	keyAIModel   = "support_ai_model"
	keyAIBaseURL = "support_ai_base_url"
	// keyAIKey holds the provider's API key encrypted with APP_KEY.
	keyAIKey      = "support_ai_key"
	keyAIProvider = "support_ai_provider"
	// keyAgents lists, as JSON user ids, the accounts new chats go to.
	keyAgents = "support_agents"
)

const (
	ModeOff   = "off"
	ModeOwn   = "own"
	ModeLinks = "links"

	StrategyRandom   = "random"
	StrategySequence = "sequence"

	ProviderCompatible = "openai_compatible"
)

// providers are the AI providers ctx's console may translate with. Tenants
// don't get the OpenAI-compatible one: its base URL would let a tenant make
// the server call any address, its own network included.
func providers(ctx context.Context) []string {
	if onPlatform(ctx) {
		return []string{"anthropic", "openai", "gemini", ProviderCompatible}
	}
	return []string{"anthropic", "openai", "gemini"}
}

// Link is an outside support page, such as a WeCom or WhatsApp chat link.
type Link struct {
	Name string `json:"name"`
	URL  string `json:"url"`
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
	Mode       string  `json:"mode"`
	Strategy   string  `json:"strategy"`
	Links      []Link  `json:"links"`
	AIProvider string  `json:"ai_provider"`
	AIModel    string  `json:"ai_model"`
	AIBaseURL  string  `json:"ai_base_url"`
	HasAIKey   bool    `json:"has_ai_key"`
	Agents     []int64 `json:"agents"`
}

func loadSettings(ctx context.Context) (Settings, error) {
	values, err := settings.Map(ctx)
	if err != nil {
		return Settings{}, err
	}
	s := Settings{
		Mode:       values[keyMode],
		Strategy:   values[keyStrategy],
		Links:      []Link{},
		AIProvider: values[keyAIProvider],
		AIModel:    values[keyAIModel],
		AIBaseURL:  values[keyAIBaseURL],
		HasAIKey:   values[keyAIKey] != "",
		Agents:     []int64{},
	}
	if s.Mode == "" {
		s.Mode = ModeOff
	}
	if s.Strategy == "" {
		s.Strategy = StrategyRandom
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
	return s, nil
}

func (s Settings) changes() map[string]any {
	return map[string]any{
		keyMode: s.Mode, keyStrategy: s.Strategy, keyLinks: s.Links,
		keyAIProvider: s.AIProvider, keyAIModel: s.AIModel, keyAIBaseURL: s.AIBaseURL, "support_ai_key_set": s.HasAIKey, keyAgents: s.Agents,
	}
}

// translator is the provider Settings name for translating, or ok false
// while none is set.
func translator(ctx context.Context) (target ai.ProviderTarget, ok bool, err error) {
	s, err := loadSettings(ctx)
	if err != nil || s.AIProvider == "" {
		return target, false, err
	}
	key := ""
	if sealed, err := settings.Get(ctx, keyAIKey, ""); err != nil {
		return target, false, err
	} else if sealed != "" {
		if key, err = crypt.DecryptString(ctx, sealed); err != nil {
			return target, false, err
		}
	}
	switch s.AIProvider {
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
	return target, true, nil
}

// SettingsForm leaves the saved API key alone when AIKey is empty, so the
// page never has to send it back.
type SettingsForm struct {
	Mode       string  `json:"mode"`
	Strategy   string  `json:"strategy"`
	Links      []Link  `json:"links"`
	AIProvider string  `json:"ai_provider"`
	AIModel    string  `json:"ai_model"`
	AIBaseURL  string  `json:"ai_base_url"`
	AIKey      string  `json:"ai_key"`
	Agents     []int64 `json:"agents"`
}

func (f *SettingsForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Mode, rule.Required, rule.In(ModeOff, ModeOwn, ModeLinks)),
		rule.Field(&f.Strategy, rule.Required, rule.In(StrategyRandom, StrategySequence)),
		rule.Field(&f.Links, rule.When(f.Mode == ModeLinks, rule.Required), rule.Max(20)),
		rule.Field(&f.AIProvider, rule.Func(providerOffered)),
		rule.Field(&f.AIModel, rule.Max(100)),
		rule.Field(&f.AIBaseURL, rule.When(f.AIProvider == ProviderCompatible, rule.Required), rule.Max(500), rule.URL),
		rule.Field(&f.AIKey, rule.Max(500)),
		rule.Field(&f.Agents, rule.Max(200), rule.Func(f.agentsAreStaff)),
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
	values := map[string]string{
		keyMode:       f.Mode,
		keyStrategy:   f.Strategy,
		keyLinks:      string(links),
		keyAgents:     string(agents),
		keyAIProvider: f.AIProvider,
		keyAIModel:    f.AIModel,
		keyAIBaseURL:  f.AIBaseURL,
	}
	moved := f.AIProvider != before.AIProvider || (f.AIProvider == ProviderCompatible && f.AIBaseURL != before.AIBaseURL)
	switch {
	case f.AIProvider == "":
		values[keyAIKey] = ""
		values[keyAIModel] = ""
		values[keyAIBaseURL] = ""
	case f.AIKey != "":
		sealed, err := crypt.EncryptString(ctx, f.AIKey)
		if err != nil {
			return err
		}
		values[keyAIKey] = sealed
	case moved:
		values[keyAIKey] = ""
	}
	return settings.PutMany(ctx, values)
}

func SettingsUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[SettingsForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := loadSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	// A self-hosted OpenAI-compatible server may take no key.
	needsKey := form.AIProvider != "" && form.AIProvider != ProviderCompatible
	if needsKey && form.AIKey == "" && (!before.HasAIKey || before.AIProvider != form.AIProvider) {
		return i18n.Invalid(r, "ai_key", "Enter the provider's API key.")
	}
	if err := saveSettings(r, &form, before); err != nil {
		return web.Fail(err)
	}
	after, err := loadSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, before.changes(), after.changes())
	i18n.Flash(r, "status", "Support settings saved.")
	return web.RedirectRoute(routeName(r, "settings.edit"))
}

var settingsSection = module.Section{
	Page:  "settings",
	Label: "Support",
	Props: func(r *web.Request) (any, error) {
		s, err := loadSettings(r)
		if err != nil {
			return nil, err
		}
		widget, err := urls.Route(r, "public.support.widget")
		if err != nil {
			return nil, err
		}
		// shortcut: every account is offered at once; page it if consoles grow past a few thousand.
		users, err := staff(r, nil)
		if err != nil {
			return nil, err
		}
		accounts := make([]map[string]any, len(users))
		for i, u := range users {
			accounts[i] = map[string]any{"id": u.ID, "name": u.Name, "email": u.Email}
		}
		return map[string]any{"support": s, "providers": providers(r), "widget_url": widget, "accounts": accounts}, nil
	},
}
