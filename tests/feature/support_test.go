package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/aitest"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/internal/tenancy"
	"app/models"
	"app/modules/members"
	"app/modules/settings"
	"app/modules/support"
)

const supportURL = platformURL + "/support"

func saveSupport(t *testing.T, as *laraveltest.Client, values url.Values) {
	t.Helper()
	as.Put(platformURL+"/platform/support/settings", values).AssertRedirect("/platform/support/settings")
}

func startChat(visitor *laraveltest.Client, name, language, body string) {
	visitor.Post(supportURL, url.Values{"name": {name}, "language": {language}, "body": {body}}).AssertRedirect("/support")
}

func onlyChat(t *testing.T, client *laraveltest.Client, name string) support.Conversation {
	t.Helper()
	c, err := model.Query[support.Conversation]().Where("visitor_name", "=", name).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// deskPath is where the agents' desk shows c, as the console redirects to it.
func deskPath(c support.Conversation) string {
	return "/platform/support/chats/" + strconv.FormatInt(c.ID, 10)
}

func chatPath(c support.Conversation) string {
	return platformURL + "/platform/support/chats/" + strconv.FormatInt(c.ID, 10)
}

func TestSupportIsOffUntilSettingsTurnItOn(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn)

	client.Get(supportURL).AssertNotFound()
	client.Post(supportURL, url.Values{"name": {"Ann"}, "language": {"en"}, "body": {"Hi"}}).AssertNotFound()
	client.Get(acmeURL + "/support").AssertNotFound()
}

func TestSupportLinksAreTakenInTurn(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	as := client.ActingAs(&admin)

	as.Put(platformURL+"/platform/support/settings", url.Values{"mode": {"links"}, "strategy": {"sequence"}}).
		AssertInvalid("links")
	saveSupport(t, as, url.Values{
		"mode": {"links"}, "strategy": {"sequence"},
		"links[0][name]": {"WeCom"}, "links[0][url]": {"https://work.weixin.qq.com/kfid/a"},
		"links[1][name]": {"WhatsApp"}, "links[1][url]": {"https://wa.me/100"},
	})

	visitor := client.NewBrowser()
	visitor.Get(supportURL).AssertRedirect("https://work.weixin.qq.com/kfid/a")
	visitor.Get(supportURL).AssertRedirect("https://wa.me/100")
	visitor.Get(supportURL).AssertRedirect("https://work.weixin.qq.com/kfid/a")

	// An offline link is passed over; with every link offline, visitors are told so.
	saveSupport(t, as, url.Values{
		"mode": {"links"}, "strategy": {"sequence"},
		"links[0][name]": {"WeCom"}, "links[0][url]": {"https://work.weixin.qq.com/kfid/a"}, "links[0][offline]": {"1"},
		"links[1][name]": {"WhatsApp"}, "links[1][url]": {"https://wa.me/100"},
	})
	visitor.Get(supportURL).AssertRedirect("https://wa.me/100")
	visitor.Get(supportURL).AssertRedirect("https://wa.me/100")
	saveSupport(t, as, url.Values{
		"mode": {"links"}, "strategy": {"sequence"},
		"links[0][name]": {"WeCom"}, "links[0][url]": {"https://work.weixin.qq.com/kfid/a"}, "links[0][offline]": {"1"},
	})
	visitor.Get(supportURL).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("unavailable", true).Etc()
	})
}

func TestSupportChatGoesToOnlineAgentsInTurnAndIsTranslated(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	queued := queuetest.New(client, queuetest.Only(support.Translate{}))
	ai := aitest.New(client).PreventStrayPrompts()
	as := client.ActingAs(&admin)
	saveSupport(t, as, url.Values{
		"mode": {"own"}, "strategy": {"sequence"},
		"ai_provider": {"anthropic"}, "ai_key": {"sk-ant-test"}, "ai_visitors": {"1"}, "ai_replies": {"1"},
	})
	sealed, err := settings.Get(client.Context(), "support_ai_key", "")
	if err != nil || sealed == "" || sealed == "sk-ant-test" {
		t.Fatalf("key stored as %q, err=%v", sealed, err)
	}

	agent := userWith(t, client, "agent@example.com")
	if _, err := db.Table("users").WhereEq("id", agent.ID).Update(client.Context(), db.Values{"locale": "zh"}); err != nil {
		t.Fatal(err)
	}
	saveSupport(t, as, url.Values{
		"mode": {"own"}, "strategy": {"sequence"}, "ai_provider": {"anthropic"}, "ai_visitors": {"1"}, "ai_replies": {"1"},
		"agents[0]": {strconv.FormatInt(admin.ID, 10)}, "agents[1]": {strconv.FormatInt(agent.ID, 10)},
	})
	helper := client.ActingAs(&agent)
	as.Get(platformURL + "/platform/support/chats").AssertOK().AssertInertia("admin/support/Index")
	helper.Get(platformURL + "/platform/support/chats").AssertOK()

	first, second := client.NewBrowser(), client.NewBrowser()
	startChat(first, "Ann", "en", "Where is my invoice?")
	startChat(second, "Bob", "en", "Hello")
	ann, bob := onlyChat(t, client, "Ann"), onlyChat(t, client, "Bob")
	if ann.AgentID == nil || bob.AgentID == nil || *ann.AgentID == *bob.AgentID {
		t.Fatalf("chats were not taken in turn: ann=%v bob=%v", ann.AgentID, bob.AgentID)
	}
	chat := ann
	if *bob.AgentID == agent.ID {
		chat = bob
	}
	client.AssertDatabaseHas("notifications", db.Values{"user_id": agent.ID, "type": support.NotifyAssigned})

	// The agent reads Chinese, so the visitor's message is translated for them.
	var asked support.Translate
	queued.AssertPushed(func(job queuetest.Job[support.Translate]) bool {
		if job.Job.Language == "zh" {
			asked = job.Job
			return true
		}
		return false
	})
	ai.Respond(aitest.Text("你好"))
	queuetest.Attempt(t, client.Context(), asked).AssertSucceeded()
	queuetest.Attempt(t, client.Context(), asked).AssertSucceeded()
	ai.AssertPromptedCount(1)

	helper.Get(platformURL + deskPath(chat)).
		AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.First("conversation.messages", func(m *webtest.JSON) {
			m.Equals("translation", "你好").Etc()
		}).Etc()
	})

	// The agent's reply goes back translated into the visitor's English.
	helper.Post(chatPath(chat)+"/messages", url.Values{"body": {"马上处理"}}).AssertRedirect(deskPath(chat))
	queued.AssertPushed(func(job queuetest.Job[support.Translate]) bool { return job.Job.Language == "en" })
}

func TestSupportTranslatesWithMachineTranslationServices(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	queued := queuetest.New(client, queuetest.Only(support.Translate{}))
	services := httpclienttest.New(client).
		Respond("api-free.deepl.com/v2/translate", httpclienttest.JSON(map[string]any{"translations": []map[string]string{{"text": "你好"}}})).
		Respond("tmt.tencentcloudapi.com", httpclienttest.JSON(map[string]any{"Response": map[string]string{"TargetText": "您好"}}))
	if _, err := db.Table("users").WhereEq("id", admin.ID).Update(client.Context(), db.Values{"locale": "zh"}); err != nil {
		t.Fatal(err)
	}
	as := client.ActingAs(&admin)
	agents := url.Values{"mode": {"own"}, "strategy": {"sequence"}, "agents[0]": {strconv.FormatInt(admin.ID, 10)}}
	with := func(extra url.Values) url.Values {
		values := url.Values{}
		for k, v := range agents {
			values[k] = v
		}
		for k, v := range extra {
			values[k] = v
		}
		return values
	}
	saveSupport(t, as, with(url.Values{"ai_provider": {support.ProviderDeepL}, "ai_key": {"deepl-key:fx"}, "ai_visitors": {"1"}, "ai_replies": {"1"}}))
	as.Get(platformURL + "/platform/support/chats").AssertOK()
	startChat(client.NewBrowser(), "Ann", "en", "Hello")

	var job support.Translate
	queued.AssertPushed(func(j queuetest.Job[support.Translate]) bool {
		job = j.Job
		return j.Job.Language == "zh"
	})
	queuetest.Attempt(t, client.Context(), job).AssertSucceeded()
	client.AssertDatabaseHas("support_translations", db.Values{"message_id": job.MessageID, "language": "zh", "body": "你好"})
	services.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Header.Get("Authorization") == "DeepL-Auth-Key deepl-key:fx" && strings.Contains(string(req.Body), `"target_lang":"ZH-HANS"`)
	})

	// Tencent signs with a SecretId and SecretKey pair.
	as.Put(platformURL+"/platform/support/settings", with(url.Values{"ai_provider": {support.ProviderTencent}, "ai_key": {"secret"}})).
		AssertInvalid("ai_key_id")
	saveSupport(t, as, with(url.Values{"ai_provider": {support.ProviderTencent}, "ai_key_id": {"AKIDtest"}, "ai_key": {"secret"}}))
	if _, err := model.Query[support.Translation]().WhereEq("message_id", job.MessageID).Delete(client.Context()); err != nil {
		t.Fatal(err)
	}
	queuetest.Attempt(t, client.Context(), job).AssertSucceeded()
	client.AssertDatabaseHas("support_translations", db.Values{"message_id": job.MessageID, "language": "zh", "body": "您好"})
	services.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.HasPrefix(req.Header.Get("Authorization"), "TC3-HMAC-SHA256 Credential=AKIDtest/") &&
			req.Header.Get("X-TC-Action") == "TextTranslate" && strings.Contains(string(req.Body), `"Target":"zh"`)
	})
}

func TestSupportChatWaitsWhenNoAgentIsOnlineAndCanBeHandedOver(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	queuetest.New(client, queuetest.Only(support.Translate{}))
	as := client.ActingAs(&admin)
	agent := userWith(t, client, "agent@example.com")
	saveSupport(t, as, url.Values{"mode": {"own"}, "strategy": {"random"}, "agents[0]": {strconv.FormatInt(agent.ID, 10)}})
	helper := client.ActingAs(&agent)
	// The admin oversees the desk without being an agent, so isn't given chats.
	as.Get(platformURL + "/platform/support/chats").AssertOK()

	visitor := client.NewBrowser()
	startChat(visitor, "Ann", "en", "Anyone there?")
	chat := onlyChat(t, client, "Ann")
	if chat.AgentID != nil {
		t.Fatalf("chat went to agent %d with nobody online", *chat.AgentID)
	}

	// Replying to a waiting chat takes it; another agent then can't reply.
	as.Post(chatPath(chat)+"/messages", url.Values{"body": {"I'm here"}}).AssertRedirect(deskPath(chat))
	chat = onlyChat(t, client, "Ann")
	if chat.AgentID == nil || *chat.AgentID != admin.ID {
		t.Fatalf("agent=%v", chat.AgentID)
	}
	client.AssertDatabaseMissing("notifications", db.Values{"user_id": admin.ID, "type": support.NotifyAssigned})
	helper.Post(chatPath(chat)+"/messages", url.Values{"body": {"Me too"}}).AssertInvalid("body")

	as.Put(chatPath(chat)+"/agent", url.Values{"agent_id": {strconv.FormatInt(agent.ID, 10)}}).AssertRedirect(deskPath(chat))
	client.AssertDatabaseHas("support_conversations", db.Values{"id": chat.ID, "agent_id": agent.ID})
	client.AssertDatabaseHas("notifications", db.Values{"user_id": agent.ID, "type": support.NotifyAssigned})
	stranger := userWith(t, client, "viewer@example.com", "settings.view")
	as.Put(chatPath(chat)+"/agent", url.Values{"agent_id": {strconv.FormatInt(stranger.ID, 10)}}).AssertInvalid("agent_id")
	client.ActingAs(&stranger).Get(chatPath(chat)).AssertForbidden()
	helper.Post(chatPath(chat)+"/messages", url.Values{"body": {"Taking over"}}).AssertRedirect(deskPath(chat))

	// Three messages, and lines saying who joined and who it was handed to.
	visitor.Get(supportURL).AssertOK().AssertInertia("public/Support").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("conversation.messages", 5).Etc()
	})
	visitor.Post(supportURL+"/messages", url.Values{"body": {"Thanks"}}).AssertRedirect("/support")

	helper.Delete(chatPath(chat)).AssertRedirect("/platform/support/chats")
	visitor.Post(supportURL+"/messages", url.Values{"body": {"Hello?"}}).AssertInvalid("body")
	startChat(visitor, "Ann", "en", "One more thing")
	visitor.Get(supportURL).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("conversation.status", support.StatusOpen).Count("conversation.messages", 2).Etc()
	})
}

func TestSupportTranslationNeedsAKey(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn)
	as := client.ActingAs(&admin)

	as.Put(platformURL+"/platform/support/settings", url.Values{
		"mode": {"own"}, "strategy": {"random"}, "ai_provider": {"openai"},
	}).AssertInvalid("ai_key")
	as.Put(platformURL+"/platform/support/settings", url.Values{
		"mode": {"own"}, "strategy": {"random"}, "ai_provider": {support.ProviderCompatible},
	}).AssertInvalid("ai_base_url")
	saveSupport(t, as, url.Values{
		"mode": {"own"}, "strategy": {"random"}, "ai_provider": {support.ProviderCompatible},
		"ai_base_url": {"http://127.0.0.1:8000/v1"}, "ai_model": {"qwen3"}, "ai_key": {"sk-local"},
	})
	assertKeySaved := func(want bool) {
		t.Helper()
		sealed, err := settings.Get(client.Context(), "support_ai_key", "")
		if err != nil || (sealed != "") != want {
			t.Fatalf("key saved=%v, want %v (err=%v)", sealed != "", want, err)
		}
	}
	assertKeySaved(true)

	// The key is never sent to a server it wasn't entered for.
	saveSupport(t, as, url.Values{
		"mode": {"own"}, "strategy": {"random"}, "ai_provider": {support.ProviderCompatible},
		"ai_base_url": {"https://elsewhere.example/v1"},
	})
	assertKeySaved(false)
}

func TestTenantUsersAskPlatformSupportFromTheirConsole(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	as := client.ActingAs(&admin)
	saveSupport(t, as, url.Values{"mode": {"own"}, "strategy": {"random"}, "agents[0]": {strconv.FormatInt(admin.ID, 10)}})
	as.Get(platformURL + "/platform/support/chats").AssertOK()

	owner := acmeOwner(t, client)
	owner.Get(acmeURL + "/admin/help").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("available", true).Equals("conversation", nil).Etc()
	})
	owner.Post(acmeURL+"/admin/help", url.Values{"body": {"I can't export users"}}).AssertRedirect("/admin/help")
	owner.Post(acmeURL+"/admin/help", url.Values{"body": {"It times out"}}).AssertRedirect("/admin/help")

	chat := onlyChat(t, client, "Owner")
	if chat.TenantID == nil || *chat.TenantID != acme.ID || chat.RequesterID == nil || chat.AgentID == nil || *chat.AgentID != admin.ID {
		t.Fatalf("chat=%+v", chat)
	}
	as.Get(platformURL + deskPath(chat)).AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("conversation.tenant.name", "Acme").Count("conversation.messages", 3).Etc()
	})

	as.Post(chatPath(chat)+"/messages", url.Values{"body": {"Looking into it"}}).AssertRedirect(deskPath(chat))
	owner.Get(acmeURL + "/admin/help").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Count("conversation.messages", 4).Etc()
	})

	// The user left Help: the next reply reminds them in their own console.
	platform := tenancy.AsPlatform(client.Context())
	if err := tenancy.Cache(platform).Forget(platform, "support:visitor-online:"+strconv.FormatInt(chat.ID, 10)); err != nil {
		t.Fatal(err)
	}
	as.Post(chatPath(chat)+"/messages", url.Values{"body": {"Fixed it"}}).AssertRedirect(deskPath(chat))
	inAcme, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	reminded, err := model.Query[models.Notification]().Where("type", "=", support.NotifyReplied).Count(inAcme)
	if err != nil || reminded != 1 {
		t.Fatalf("tenant user reminders=%d err=%v", reminded, err)
	}

	as.Delete(chatPath(chat)).AssertRedirect("/platform/support/chats")
	owner.Post(acmeURL+"/admin/help/messages", url.Values{"body": {"Thanks"}}).AssertInvalid("body")

	saveSupport(t, as, url.Values{"mode": {"off"}, "strategy": {"random"}})
	owner.Get(acmeURL + "/admin/help").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("available", false).Etc()
	})
	owner.Post(acmeURL+"/admin/help", url.Values{"body": {"Hello?"}}).AssertNotFound()
}

func TestWorkspaceAgentsAnswerTheirMembers(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	as := client.ActingAs(&admin)

	// A workspace may not point translation at an address of its choosing.
	as.Put("/admin/support/settings", url.Values{
		"mode": {"own"}, "strategy": {"random"}, "ai_provider": {"openai_compatible"}, "ai_base_url": {"http://10.0.0.1"},
	}).AssertInvalid("ai_provider")
	as.Put("/admin/support/settings", url.Values{"mode": {"own"}, "strategy": {"random"}, "agents[0]": {"999"}}).
		AssertInvalid("agents")
	as.Put("/admin/support/settings", url.Values{"mode": {"own"}, "strategy": {"random"}, "agents[0]": {strconv.FormatInt(admin.ID, 10)}}).
		AssertRedirect("/admin/support/settings")
	as.Get("/admin/support/chats").AssertOK().AssertInertia("admin/support/Index")
	as.Get("/admin/help").AssertNotFound()

	as.Post("/admin/members", url.Values{
		"name": {"Alice"}, "phone": {""}, "email": {"alice@members.test"},
		"note": {""}, "status": {"active"}, "password": {"Password123"},
	}).AssertRedirect("/admin/members")
	alice, err := model.Query[members.Member]().Where("email", "=", "alice@members.test").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	signIn := func() *laraveltest.Client {
		browser := client.NewBrowser()
		browser.Post("/members/login", url.Values{"email": {"alice@members.test"}, "password": {"Password123"}}).
			AssertRedirect("/members/account")
		return browser
	}

	phone := signIn()
	phone.Post("/support", url.Values{"name": {"Someone else"}, "language": {"en"}, "body": {"Where is my order?"}}).
		AssertRedirect("/support")
	chat := onlyChat(t, client, "Alice")
	if chat.RequesterID == nil || *chat.RequesterID != alice.ID || chat.VisitorEmail != "alice@members.test" ||
		chat.AgentID == nil || *chat.AgentID != admin.ID {
		t.Fatalf("chat=%+v", chat)
	}
	desk := "/admin/support/chats/" + strconv.FormatInt(chat.ID, 10)
	as.Post(desk+"/messages", url.Values{"body": {"It ships today"}}).AssertRedirect(desk)

	// Alice sees the same chat on another device.
	laptop := signIn()
	laptop.Get("/support").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("conversation.id", chat.ID).Count("conversation.messages", 3).Etc()
	})

	as.Delete(desk).AssertRedirect("/admin/support/chats")
	laptop.Post("/support", url.Values{"name": {"Alice"}, "language": {"en"}, "body": {"One more question"}}).
		AssertRedirect("/support")
	started, err := model.Query[support.Conversation]().Where("requester_id", "=", alice.ID).Count(client.Context())
	if err != nil || started != 2 {
		t.Fatalf("chats=%d err=%v", started, err)
	}
}
