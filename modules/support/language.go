package support

import (
	laravel "go.laravel.com"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
)

// languagePattern is a BCP 47 tag of a language, with a region or script.
const languagePattern = `^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})?$`

// LanguageForm is a language to translate into, or that a visitor uses.
type LanguageForm struct {
	Language string `json:"language"`
}

func (f *LanguageForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Language, rule.Required, rule.Regex(languagePattern)))
}

// LanguageUpdate corrects the language of an open chat's visitor, who may
// have chosen another than they write in.
func LanguageUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[LanguageForm]()
	if err != nil {
		return web.Fail(err)
	}
	c, stop := findOpen(r)
	if stop != nil {
		return stop
	}
	if err := setLanguage(r, &c, form.Language); err != nil {
		return web.Fail(err)
	}
	return backTo(r, c)
}

// MessageTranslationStore answers with a message's words in the language
// the agent picked, keeping them so asking again costs nothing.
func MessageTranslationStore(r *web.Request) *web.Response {
	form, err := r.Validate[LanguageForm]()
	if err != nil {
		return web.Fail(err)
	}
	c, err := model.Query[Conversation]().FromRoute(r, "conversation")
	if err != nil {
		return web.Fail(err)
	}
	id, err := r.PathInt("message")
	if err != nil {
		return web.Fail(err)
	}
	m, err := model.Query[Message]().WhereEq("conversation_id", c.ID).WhereIn("sender", agentSees).
		WhereNull("recalled_at").Find(r, id)
	if err != nil {
		return web.Fail(err)
	}
	text, err := translateMessage(r, m, form.Language)
	return answerTranslation(r, text, err)
}

// DraftForm is a reply an agent wants to see in Language before sending it.
type DraftForm struct {
	Body     string `json:"body"`
	Language string `json:"language"`
}

func (f *DraftForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body, rule.Required, rule.Max(2000)),
		rule.Field(&f.Language, rule.Required, rule.Regex(languagePattern)),
	)
}

// TranslationStore answers with a draft reply's words in another language.
func TranslationStore(r *web.Request) *web.Response {
	form, err := r.Validate[DraftForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := model.Query[Conversation]().FromRoute(r, "conversation"); err != nil {
		return web.Fail(err)
	}
	text, err := translateText(r, form.Body, form.Language)
	return answerTranslation(r, text, err)
}

// answerTranslation answers with text, or says why there is none.
func answerTranslation(r *web.Request, text string, err error) *web.Response {
	if err != nil {
		laravel.Report(r, err)
		return i18n.InvalidText(r, "language", whyFailed(err))
	}
	if text == "" {
		return i18n.Invalid(r, "language", "The translation provider doesn't offer this language.")
	}
	return web.JSON(map[string]any{"text": text})
}
