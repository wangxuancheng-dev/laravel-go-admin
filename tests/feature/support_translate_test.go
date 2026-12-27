package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/models"
	"app/modules/support"
)

func TestSupportAgentsTranslateWhatTheyChoose(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	queued := queuetest.New(client, queuetest.Only(support.Translate{}))
	services := httpclienttest.New(client).Respond("api-free.deepl.com/v2/translate",
		httpclienttest.JSON(map[string]any{"translations": []map[string]string{{"text": "translated"}}}))
	if _, err := db.Table("users").WhereEq("id", admin.ID).Update(client.Context(), db.Values{"locale": "zh"}); err != nil {
		t.Fatal(err)
	}
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, url.Values{"ai_provider": {support.ProviderDeepL}, "ai_key": {"k:fx"}})
	as.Get("/admin/support/chats").AssertOK()
	visitor, chat := visit(t, client, "Ann", "Hello")

	// With both switches off, nothing is translated by itself.
	queued.AssertNothingPushed()
	hello, err := model.Query[support.Message]().WhereEq("body", "Hello").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	translate := desk(chat) + "/messages/" + strconv.FormatInt(hello.ID, 10) + "/translations"
	as.PostJSON(translate, map[string]any{"language": "zh"}).AssertOK().AssertJSONPath("text", "translated")
	as.PostJSON(translate, map[string]any{"language": "zh"}).AssertOK().AssertJSONPath("text", "translated")
	services.AssertSentCount(1)
	as.GetJSON(desk(chat)+"/messages?q=Hello").AssertOK().AssertJSONPath("messages.0.translation", "translated")
	as.PostJSON(translate, map[string]any{"language": "th"}).AssertUnprocessable()
	visitor.PostJSON("/support/messages/"+strconv.FormatInt(hello.ID, 10)+"/translations", map[string]any{"language": "zh"}).AssertNotFound()

	// A reply goes out with the translation the agent checked; the language they picked becomes the chat's.
	as.PostJSON(desk(chat)+"/translations", map[string]any{"body": "马上处理", "language": "fr"}).AssertOK().AssertJSONPath("text", "translated")
	as.Post(desk(chat)+"/messages", url.Values{"body": {"马上处理"}, "translation": {"Tout de suite"}}).AssertInvalid("language")
	as.Post(desk(chat)+"/messages", url.Values{"body": {"马上处理"}, "translation": {"Tout de suite"}, "language": {"fr"}}).AssertRedirect(desk(chat))
	visitor.GetJSON("/support/messages?q=suite").AssertOK().
		AssertJSONPath("messages.0.body", "马上处理").AssertJSONPath("messages.0.translation", "Tout de suite")
	if got := onlyChat(t, client, "Ann").VisitorLanguage; got != "fr" {
		t.Fatalf("visitor language=%q", got)
	}
	queued.AssertNothingPushed()

	// Changing a reply the visitor reads translated has its new words translated too.
	reply, err := model.Query[support.Message]().WhereEq("sender", support.FromAgent).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	as.Put(desk(chat)+"/messages/"+strconv.FormatInt(reply.ID, 10), url.Values{"body": {"明天处理"}}).AssertRedirect(desk(chat))
	queued.AssertPushed(func(job queuetest.Job[support.Translate]) bool {
		return job.Job.MessageID == reply.ID && job.Job.Language == "fr"
	})

	as.Put(desk(chat)+"/language", url.Values{"language": {"not a language"}}).AssertInvalid("language")
	as.Put(desk(chat)+"/language", url.Values{"language": {"ja"}}).AssertRedirect(desk(chat))
	client.AssertDatabaseHas("support_conversations", db.Values{"id": chat.ID, "visitor_language": "ja"})
}

func TestSupportSaysWhenATranslationFails(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	services := httpclienttest.New(client).Respond("api-free.deepl.com/v2/translate", httpclienttest.Status(403))
	as := client.ActingAs(&admin)
	ownSupport(t, as, []models.User{admin}, url.Values{"ai_provider": {support.ProviderDeepL}, "ai_key": {"k:fx"}})
	as.Get("/admin/support/chats").AssertOK()
	_, chat := visit(t, client, "Ann", "Hello")
	res := as.PostJSON(desk(chat)+"/translations", map[string]any{"body": "Hi", "language": "fr"}).AssertUnprocessable()
	if !strings.Contains(res.Body, "refused the API key") {
		t.Fatalf("body=%s", res.Body)
	}

	// The reason stays on the desk and in Settings, for what fails in the background too.
	as.Get(desk(chat)).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("translation_problem.reason", "The translation provider refused the API key. Check it in Settings.").Etc()
	})
	as.Post("/admin/support/settings/translation-tests", nil).AssertRedirect("/admin/support/settings")
	as.Get("/admin/support/settings").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Has("translation_problem.reason").Etc()
	})

	// Until settings are saved again, or a translation works.
	services.Respond("api.deepl.com/v2/translate", httpclienttest.JSON(map[string]any{"translations": []map[string]string{{"text": "Bonjour"}}}))
	ownSupport(t, as, []models.User{admin}, url.Values{"ai_provider": {support.ProviderDeepL}, "ai_key": {"paid"}})
	as.Post("/admin/support/settings/translation-tests", nil).AssertRedirect("/admin/support/settings")
	as.Get("/admin/support/settings").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("translation_problem", nil).Etc()
	})
	services.AssertSentCount(3)
}

func TestSupportTranslatesRepliesButNotVisitorsByDefault(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	queued := queuetest.New(client, queuetest.Only(support.Translate{}))
	services := httpclienttest.New(client).PreventStrayRequests()
	if _, err := db.Table("users").WhereEq("id", admin.ID).Update(client.Context(), db.Values{"locale": "zh"}); err != nil {
		t.Fatal(err)
	}
	as := client.ActingAs(&admin)
	as.Get("/admin/support/settings").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("support.ai_replies", true).Equals("support.ai_visitors", false).Etc()
	})
	ownSupport(t, as, []models.User{admin}, url.Values{
		"ai_provider": {support.ProviderDeepL}, "ai_key": {"k:fx"}, "ai_replies": {"1"},
	})
	as.Get("/admin/support/chats").AssertOK()
	_, chat := visit(t, client, "Ann", "Hello")
	queued.AssertNothingPushed()

	// A reply sent with a checked translation isn't paid for again.
	as.Post(desk(chat)+"/messages", url.Values{"body": {"马上处理"}, "translation": {"Right away"}, "language": {"en"}}).AssertRedirect(desk(chat))
	var job support.Translate
	queued.AssertPushed(func(j queuetest.Job[support.Translate]) bool {
		job = j.Job
		return j.Job.Language == "en"
	})
	queuetest.Attempt(t, client.Context(), job).AssertSucceeded()
	services.AssertNothingSent()
	client.AssertDatabaseHas("support_translations", db.Values{"message_id": job.MessageID, "language": "en", "body": "Right away"})
}
