package feature_test

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"maps"
	"math"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/actions"
	"app/handlers/apiclients"
	"app/handlers/apitokens"
	"app/handlers/passwords"
	"app/handlers/webhooks"
	"app/internal/i18n"
	"app/mails"
	"app/models"
	"app/modules/articles"
	"app/modules/dictionaries"
	"app/modules/media"
	"app/modules/members"
	"app/modules/orders"
	"app/modules/payments"
	"app/modules/settings"
	"app/modules/tasks"
	"app/notifications"
	"app/oplog"
	"app/seclog"
)

// moduleContracts are the calls that modules made by make:module add from
// their own test files.
var moduleContracts []func(c *contract, api *laraveltest.Client)

// TestOpenAPIMatchesTheAPI calls every /api/v1 operation and compares what it
// takes and answers with handlers/openapi/openapi.yaml, field by field. A field
// added to or dropped from a form, a query or a response fails here until the
// document says so; a new operation fails until it is called here. The
// visitors' API has its own document and test, TestOpenAPIMatchesTheVisitorsAPI.
func TestOpenAPIMatchesTheAPI(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	emails := mailtest.New(client)
	guest := client.NewBrowser()
	api := apiToken(t, client, admin.Email, "Admin123")
	c := newContract(t, guest, "/api/v1")

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	// Rows that fill the optional fields: a relation, a disabled account, a
	// deleted one that still has a log.
	department, err := actions.CreateDepartment(ctx, actions.DepartmentInput{Name: "Sales"})
	must(err)
	member := userWith(t, client, "contract@example.com", "articles.view")
	must(model.Update(ctx, &member, db.Values{
		"department_id": department.ID, "provider": "google", "disabled_at": date.Now(ctx).UTC(),
	}))
	gone := userWith(t, client, "gone@example.com", "articles.view")
	must(model.Create(ctx, &models.OperationLog{UserID: &gone.ID, Method: "POST", Path: "/admin/tasks", Status: 302}))
	must(model.Create(ctx, &models.SecurityLog{UserID: &admin.ID, Event: models.SecLoginSuccess}))
	must(model.Update(ctx, &gone, db.Values{"deleted_at": date.Now(ctx).UTC()}))

	c.call("GET /openapi.json", nil, nil, func() *webtest.Response { return guest.GetJSON("/api/v1/openapi.json") })

	// Account.
	c.required("POST /tokens", guest.PostJSON("/api/v1/tokens", map[string]any{}))
	issued := c.call("POST /tokens", nil, apitokens.Issue{}, func() *webtest.Response {
		return guest.PostJSON("/api/v1/tokens", map[string]any{"email": admin.Email, "password": "Admin123", "name": "spare"})
	})
	spare := client.NewBrowser().WithToken(issued.JSON[map[string]any]()["token"].(string))
	c.call("DELETE /tokens/current", nil, nil, func() *webtest.Response { return spare.DeleteJSON("/api/v1/tokens/current") })
	apiToken(t, client, admin.Email, "Admin123")
	tokens := c.get(api, "/tokens", nil)
	c.call("DELETE /tokens/{token}", nil, nil, func() *webtest.Response {
		return api.DeleteJSON("/api/v1/tokens/" + strconv.FormatInt(firstID(t, tokens), 10))
	})
	c.get(api, "/me", nil)

	must(actions.NotifyUser(ctx, admin.ID, notifications.Notice{Type: "test", Title: i18n.Literal("Hello"), Body: i18n.Literal("Body")}))
	notices := c.get(api, "/notifications", nil)
	c.call("POST /notifications/{notification}/read", nil, nil, func() *webtest.Response {
		return api.PostJSON("/api/v1/notifications/"+strconv.FormatInt(firstID(t, notices), 10)+"/read", nil)
	})
	c.call("POST /notifications/read-all", nil, nil, func() *webtest.Response {
		return api.PostJSON("/api/v1/notifications/read-all", nil)
	})

	c.get(api, "/users", nil)
	c.show(api, "/users/{user}", member.ID)
	c.get(api, "/roles", nil)
	c.show(api, "/roles/{role}", 1)

	// Integrations.
	clientID := c.create(api, "/clients", apiclients.Issue{}, map[string]any{
		"name": "billing", "service": true, "allowed_ips": "203.0.113.7",
	})
	key := c.last.JSON[map[string]any]()["key"].(string)
	client.NewBrowser().WithToken(key).GetJSON("/api/v1/me").AssertForbidden()
	c.get(api, "/clients", nil)
	c.update(api, "/clients/{client}", clientID, apiclients.IPs{}, map[string]any{"allowed_ips": ""})
	c.get(client.NewBrowser().WithToken(key), "/me", nil)
	c.destroy(api, "/clients/{client}", clientID)

	hookID := c.create(api, "/webhooks", webhooks.Form{}, map[string]any{"url": "https://93.184.216.34/hook", "events": "*"})
	must(model.Create(ctx, &models.WebhookDelivery{
		WebhookEndpointID: hookID, Event: "article.created", Payload: "{}", Status: "success", Attempt: 1,
	}))
	c.get(api, "/webhooks", webhooks.IndexQuery{})
	c.destroy(api, "/webhooks/{webhook}", hookID)

	// Logs and usage.
	c.get(api, "/operation-logs", oplog.Filter{})
	c.get(api, "/operation-logs/export", oplog.Filter{})
	c.get(api, "/security-logs", seclog.Filter{})
	c.get(api, "/security-logs/export", seclog.Filter{})
	c.get(api, "/usage", nil)

	// Media, before the settings and articles that refer to it.
	var large bytes.Buffer
	must(png.Encode(&large, image.NewGray(image.Rect(0, 0, 1600, 900))))
	upload := func(path string, content []byte) *webtest.Response {
		return api.Upload("/api/v1"+path, nil, webtest.File{Field: "file", Name: "banner.png", Content: content})
	}
	c.required("POST /media", api.PostJSON("/api/v1/media", map[string]any{}))
	stored := c.call("POST /media", nil, media.StoreForm{}, func() *webtest.Response { return upload("/media", large.Bytes()) })
	c.call("POST /media", nil, media.StoreForm{}, func() *webtest.Response { return upload("/media", large.Bytes()) })
	fileID := int64(stored.JSON[map[string]any]()["id"].(float64))
	must(model.Create(ctx, &media.MediaFolder{Name: "Banners"}))
	c.get(api, "/media-folders", nil)
	c.update(api, "/media/{mediaFile}", fileID, media.UpdateForm{}, map[string]any{"alt": "A banner"})

	// Articles.
	category := articles.ArticleCategory{Name: "News"}
	must(model.Create(ctx, &category))
	c.get(api, "/article-categories", nil)
	article := map[string]any{"title": "Launch", "body": "![x](" + media.Ref(fileID) + ")", "published": true, "category_id": category.ID}
	articleID := c.create(api, "/articles", articles.ArticleForm{}, article)
	c.get(api, "/articles", articles.APIQuery{})
	c.show(api, "/articles/{article}", articleID)
	article["watermark_images"] = true
	c.update(api, "/articles/{article}", articleID, articles.ArticleForm{}, article)

	// The article now uses the file.
	c.get(api, "/media", media.IndexQuery{}, "trash") // the API never lists trashed files
	for _, size := range []string{"file", "medium", "thumb"} {
		c.show(api, "/media/{mediaFile}/"+size, fileID)
	}
	c.destroy(api, "/articles/{article}", articleID)
	var other bytes.Buffer
	must(png.Encode(&other, image.NewGray(image.Rect(0, 0, 300, 200))))
	replacement := "/media/" + strconv.FormatInt(fileID, 10) + "/replacement"
	c.required("POST /media/{mediaFile}/replacement", api.PostJSON("/api/v1"+replacement, map[string]any{}))
	c.call("POST /media/{mediaFile}/replacement", nil, media.ReplacementForm{}, func() *webtest.Response {
		return upload(replacement, other.Bytes())
	})

	// The other modules.
	general := map[string]any{"site_name": "Acme", "default_timezone": "UTC", "default_locale": "en"}
	c.get(api, "/settings", nil)
	c.update(api, "/settings", 0, settings.Form{}, general)
	c.get(api, "/settings/watermark", nil)
	c.update(api, "/settings/watermark", 0, settings.WatermarkForm{}, map[string]any{"position": "tiled", "opacity": 40})

	dictionary := dictionaries.Dictionary{Code: "contract", Name: "Contract"}
	must(model.Create(ctx, &dictionary))
	must(model.Create(ctx, &dictionaries.DictionaryItem{DictionaryID: dictionary.ID, Label: "One", Value: "1", Enabled: true}))
	c.call("GET /dictionaries/{code}", nil, nil, func() *webtest.Response { return api.GetJSON("/api/v1/dictionaries/contract") })

	task := map[string]any{"title": "Call back", "status": "open"}
	taskID := c.create(api, "/tasks", tasks.TaskForm{}, task)
	c.get(api, "/tasks", nil)
	c.show(api, "/tasks/{task}", taskID)
	c.update(api, "/tasks/{task}", taskID, tasks.TaskForm{}, task)
	c.destroy(api, "/tasks/{task}", taskID)

	person := map[string]any{"name": "Alice", "status": "active"}
	memberID := c.create(api, "/members", members.Form{}, person)
	c.get(api, "/members", nil)
	c.show(api, "/members/{member}", memberID)
	c.update(api, "/members/{member}", memberID, members.Form{}, person)
	c.destroy(api, "/members/{member}", memberID)
	unused := upload("/media", []byte("plain notes")).AssertCreated().JSON[map[string]any]()["id"].(float64)
	c.destroy(api, "/media/{mediaFile}", int64(unused))

	for _, check := range moduleContracts {
		check(c, api)
	}

	// Last: resetting the password ends every token.
	c.required("POST /forgot-password", guest.PostJSON("/api/v1/forgot-password", map[string]any{}))
	c.call("POST /forgot-password", nil, passwords.ForgotPassword{}, func() *webtest.Response {
		return guest.PostJSON("/api/v1/forgot-password", map[string]any{"email": admin.Email})
	})
	link, err := url.Parse(emails.Queued[mails.ResetPasswordEmail]()[0].Mailable.URL)
	must(err)
	c.required("POST /reset-password", guest.PostJSON("/api/v1/reset-password", map[string]any{}))
	c.call("POST /reset-password", nil, passwords.NewPassword{}, func() *webtest.Response {
		return guest.PostJSON("/api/v1/reset-password", map[string]any{
			"token": strings.TrimPrefix(link.Path, "/reset-password/"), "email": admin.Email,
			"password": "Password123", "password_confirmation": "Password123",
		})
	})

	c.finish()
}

// TestOpenAPIMatchesTheVisitorsAPI is TestOpenAPIMatchesTheAPI for
// /api/public/v1 and handlers/openapi/public.yaml.
func TestOpenAPIMatchesTheVisitorsAPI(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, _ := seeded(t, "admin@example.com")
	ctx := client.Context()
	guest := client.NewBrowser()
	c := newContract(t, guest, "/api/public/v1")
	product := enableFakePayCollectMethod(t, client)

	c.get(guest, "/openapi.json", nil)

	// Payments and orders.
	c.get(guest, "/payments/methods", nil)
	pay := map[string]any{"source": "local", "source_id": product.ID, "amount": 25, "metadata": map[string]any{"campaign": "spring"}}
	c.required("POST /payments/collect", guest.PostJSON("/api/public/v1/payments/collect", map[string]any{}))
	c.call("POST /payments/collect", nil, payments.PublicCollectForm{}, func() *webtest.Response {
		return guest.PostJSON("/api/public/v1/payments/collect", pay)
	})
	c.required("POST /orders", guest.PostJSON("/api/public/v1/orders", map[string]any{}))
	placed := c.call("POST /orders", nil, orders.PublicOrderForm{}, func() *webtest.Response {
		return guest.PostJSON("/api/public/v1/orders", pay)
	}).JSON[placedOrder]()
	c.call("GET /orders/{number}", nil, nil, func() *webtest.Response {
		return guest.GetJSON("/api/public/v1/orders/" + placed.Order.Number)
	})

	// Signing in. Texted codes need the SMS plugin, whose own tests cover the
	// answers, so only their inputs are checked.
	c.inputs("POST /members/phone/code", nil, members.PhoneBindCodeForm{}, false)
	c.inputs("POST /members/phone/tokens", nil, members.AppPhoneLoginForm{}, false)
	account := map[string]any{"name": "Rae", "email": "rae@members.test", "password": "Password123"}
	c.required("POST /members/register", guest.PostJSON(appAPI+"/register", map[string]any{}))
	registered := c.call("POST /members/register", nil, members.AppRegisterForm{}, func() *webtest.Response {
		return guest.PostJSON(appAPI+"/register", account)
	}).JSON[appToken]()
	c.required("POST /members/tokens", guest.PostJSON(appAPI+"/tokens", map[string]any{}))
	c.call("POST /members/tokens", nil, members.AppLoginForm{}, func() *webtest.Response {
		return guest.PostJSON(appAPI+"/tokens", map[string]any{"email": account["email"], "password": account["password"]})
	})

	app := client.NewBrowser().WithToken(registered.Token)
	c.get(app, "/members/me", nil)
	c.update(app, "/members/me", 0, members.AppProfileForm{}, map[string]any{"name": "Rae Lin"})

	// Refused until the member verifies, then answered.
	order := map[string]any{"source": "local", "source_id": product.ID, "amount": 25}
	c.get(app, "/members/me/orders", members.OrdersQuery{})
	if _, err := model.Query[members.Member]().WhereEq("id", registered.Member.ID).
		Update(ctx, db.Values{"email_verified_at": date.Now(ctx).UTC()}); err != nil {
		t.Fatal(err)
	}
	c.required("POST /members/me/orders", app.PostJSON(appAPI+"/me/orders", map[string]any{}))
	mine := c.call("POST /members/me/orders", nil, members.OrderForm{}, func() *webtest.Response {
		return app.PostJSON(appAPI+"/me/orders", order)
	}).AssertCreated().JSON[placedOrder]()
	c.get(app, "/members/me/orders", members.OrdersQuery{})
	c.call("GET /members/me/orders/{number}", nil, nil, func() *webtest.Response {
		return app.GetJSON(appAPI + "/me/orders/" + mine.Order.Number)
	})
	c.call("PUT /members/me/device", nil, members.DeviceForm{}, func() *webtest.Response {
		return app.PutJSON(appAPI+"/me/device", map[string]any{"provider": "jpush", "token": "reg"})
	})
	c.call("DELETE /members/tokens/current", nil, nil, func() *webtest.Response {
		return app.DeleteJSON(appAPI + "/tokens/current")
	})
	again := client.NewBrowser().PostJSON(appAPI+"/tokens", map[string]any{"email": "rae@members.test", "password": "Password123"}).
		AssertCreated().JSON[appToken]()
	c.call("DELETE /members/me", nil, members.CloseForm{}, func() *webtest.Response {
		return client.NewBrowser().WithToken(again.Token).DeleteJSON(appAPI+"/me", map[string]any{"current_password": "Password123"})
	})

	c.finish()
}

// A check that lets everything through would hide the drift it is there for.
func TestContractCheckCatchesDrift(t *testing.T) {
	c := &contract{seen: map[string]bool{}, schemas: map[string]any{
		"Item": map[string]any{"type": "object", "properties": map[string]any{
			"id": map[string]any{"type": "integer"}, "note": map[string]any{"type": "string"},
		}},
	}}
	list := map[string]any{"type": "array", "items": map[string]any{"$ref": "#/components/schemas/Item"}}
	for body, want := range map[string]string{
		`[{"id":1,"note":"x"}]`: "",
		`[{"id":1,"extra":2}]`:  "Item.extra is not documented",
		`[{"id":"1"}]`:          "Item.id is a string, documented as integer",
		`[{"id":1.5}]`:          "Item.id is a number, documented as integer",
		`[{"note":null}]`:       "Item.note is null, not documented as nullable",
	} {
		var value any
		if err := json.Unmarshal([]byte(body), &value); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(c.compare(list, value, "GET /items"), "; "); got != want {
			t.Errorf("%s: %q, want %q", body, got, want)
		}
	}
	c.seen = map[string]bool{"Item.id": true}
	if got := c.unseen(list, "GET /items", map[string]bool{}); !slices.Equal(got, []string{"Item.note"}) {
		t.Errorf("unseen = %v, want Item.note", got)
	}
}

// cursorPage finds a cursor-paginated list in a response, at any depth.
var cursorPage = regexp.MustCompile(`"next_cursor":(null|")`)

// contract compares API calls with the OpenAPI document.
type contract struct {
	t          *testing.T
	base       string
	routes     map[string]bool
	operations map[string]map[string]any
	schemas    map[string]any
	parameters map[string]any
	called     map[string]bool
	seen       map[string]bool // documented response fields that some response had
	last       *webtest.Response
}

func newContract(t *testing.T, client *laraveltest.Client, base string) *contract {
	t.Helper()
	doc := client.GetJSON(base + "/openapi.json").AssertOK().JSON[map[string]any]()
	components := doc["components"].(map[string]any)
	c := &contract{
		t: t, base: base, routes: apiOperations(t, client, base),
		operations: map[string]map[string]any{}, called: map[string]bool{}, seen: map[string]bool{},
		schemas: components["schemas"].(map[string]any),
	}
	c.parameters, _ = components["parameters"].(map[string]any)
	for path, item := range doc["paths"].(map[string]any) {
		for method, op := range item.(map[string]any) {
			c.operations[strings.ToUpper(method)+" "+path] = op.(map[string]any)
		}
	}
	return c
}

// call sends one request and checks the operation's query (the struct its
// handler reads, or nil), body (likewise) and response against the document.
func (c *contract) call(op string, query, form any, send func() *webtest.Response, ignored ...string) *webtest.Response {
	c.t.Helper()
	documented, ok := c.operations[op]
	if !ok {
		c.t.Fatalf("%s is not in the OpenAPI document", op)
	}
	res := send()
	c.last = res
	c.inputs(op, query, form, cursorPage.MatchString(res.Body), ignored...)

	answer, ok := documented["responses"].(map[string]any)[strconv.Itoa(res.Status)].(map[string]any)
	if !ok {
		c.t.Errorf("%s answered %d, which is not documented: %.300s", op, res.Status, res.Body)
		return res
	}
	schema := jsonSchema(answer)
	if !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		if schema != nil {
			c.t.Errorf("%s documents a JSON response but answered %q", op, res.Header.Get("Content-Type"))
		}
		return res
	}
	if schema == nil {
		c.t.Errorf("%s answers JSON with no documented schema: %.300s", op, res.Body)
		return res
	}
	for _, problem := range c.compare(schema, res.JSON[any](), op) {
		c.t.Errorf("%s: %s", op, problem)
	}
	return res
}

// required checks the document's required fields against the ones an empty
// body is refused for.
func (c *contract) required(op string, refused *webtest.Response) {
	c.t.Helper()
	var want []string
	schema, _ := c.bodySchema(c.operations[op])
	fields, _ := schema["required"].([]any)
	for _, field := range fields {
		want = append(want, field.(string))
	}
	var body struct {
		Errors map[string]any `json:"errors"`
	}
	if err := json.Unmarshal([]byte(refused.Body), &body); err != nil && refused.Body != "" {
		c.t.Errorf("%s with an empty body: %v", op, err)
	}
	c.sameFields(op+" required", want, slices.Collect(maps.Keys(body.Errors)))
}

func (c *contract) get(as *laraveltest.Client, path string, query any, ignored ...string) *webtest.Response {
	c.t.Helper()
	return c.call("GET "+path, query, nil, func() *webtest.Response { return as.GetJSON(c.base + path) }, ignored...)
}

func (c *contract) show(as *laraveltest.Client, path string, id int64) {
	c.t.Helper()
	c.call("GET "+path, nil, nil, func() *webtest.Response { return as.GetJSON(c.path(path, id)) })
}

func (c *contract) create(as *laraveltest.Client, path string, form any, input map[string]any) int64 {
	c.t.Helper()
	c.required("POST "+path, as.PostJSON(c.base+path, map[string]any{}))
	res := c.call("POST "+path, nil, form, func() *webtest.Response { return as.PostJSON(c.base+path, input) }).AssertCreated()
	return int64(res.JSON[map[string]any]()["id"].(float64))
}

func (c *contract) update(as *laraveltest.Client, path string, id int64, form any, input map[string]any) {
	c.t.Helper()
	c.required("PUT "+path, as.PutJSON(c.path(path, id), map[string]any{}))
	c.call("PUT "+path, nil, form, func() *webtest.Response { return as.PutJSON(c.path(path, id), input) })
}

func (c *contract) destroy(as *laraveltest.Client, path string, id int64) {
	c.t.Helper()
	c.call("DELETE "+path, nil, nil, func() *webtest.Response { return as.DeleteJSON(c.path(path, id)) })
}

// inputs checks an operation's query and body, which call does too. ignored
// names query fields the operation reads but never acts on.
func (c *contract) inputs(op string, query, form any, paged bool, ignored ...string) {
	c.t.Helper()
	documented := c.operations[op]
	c.called[op] = true
	params := slices.DeleteFunc(inputFields(query), func(name string) bool { return slices.Contains(ignored, name) })
	if paged {
		params = append(params, "cursor")
	}
	c.sameFields(op+" query", c.queryParams(documented), params)
	c.sameFields(op+" body", slices.Collect(maps.Keys(c.properties(c.bodySchema(documented)))), inputFields(form))
}

// finish reports routes the document lacks or no longer has, operations nobody called and documented response fields that
// no response had.
func (c *contract) finish() {
	c.t.Helper()
	c.sameFields("operations under "+c.base, slices.Collect(maps.Keys(c.operations)), slices.Collect(maps.Keys(c.routes)))
	visited := map[string]bool{}
	for _, op := range slices.Sorted(maps.Keys(c.operations)) {
		if !c.called[op] {
			c.t.Errorf("%s is not checked: call it in TestOpenAPIMatchesTheAPI", op)
			continue
		}
		for _, answer := range c.operations[op]["responses"].(map[string]any) {
			for _, field := range c.unseen(jsonSchema(answer.(map[string]any)), op, visited) {
				c.t.Errorf("%s is documented but no response had it: remove it from openapi.yaml, or make the test produce it", field)
			}
		}
	}
}

func (c *contract) sameFields(what string, documented, actual []string) {
	c.t.Helper()
	slices.Sort(documented)
	slices.Sort(actual)
	if !slices.Equal(documented, actual) {
		c.t.Errorf("%s: openapi.yaml has %v, the app has %v", what, documented, actual)
	}
}

// resolve follows a $ref; name is then the shared schema's own.
func (c *contract) resolve(schema map[string]any, name string) (map[string]any, string) {
	if ref, ok := schema["$ref"].(string); ok {
		name = strings.TrimPrefix(ref, "#/components/schemas/")
		schema, _ = c.schemas[name].(map[string]any)
	}
	return schema, name
}

// properties are an object schema's fields, those of allOf's parts included;
// a later part replaces an earlier one's field.
func (c *contract) properties(schema map[string]any, name string) map[string]any {
	schema, _ = c.resolve(schema, name)
	fields := map[string]any{}
	parts, _ := schema["allOf"].([]any)
	for _, part := range parts {
		maps.Copy(fields, c.properties(part.(map[string]any), name))
	}
	own, _ := schema["properties"].(map[string]any)
	maps.Copy(fields, own)
	return fields
}

// compare lists where value departs from schema, noting the fields it has.
func (c *contract) compare(schema map[string]any, value any, name string) []string {
	schema, name = c.resolve(schema, name)
	documented, _ := schema["type"].(string)
	if schema["allOf"] != nil {
		documented = "object"
	}
	actual := jsonType(value)
	switch {
	case actual == "null" && schema["nullable"] == true:
		return nil
	case actual == "null":
		return []string{name + " is null, not documented as nullable"}
	case actual != documented && !(documented == "number" && actual == "integer"):
		return []string{fmt.Sprintf("%s is a %s, documented as %s", name, actual, documented)}
	}

	var problems []string
	switch value := value.(type) {
	case []any:
		items, _ := schema["items"].(map[string]any)
		for _, item := range value {
			problems = append(problems, c.compare(items, item, name+"[]")...)
		}
	case map[string]any:
		if schema["additionalProperties"] == true {
			return nil
		}
		if each, ok := schema["additionalProperties"].(map[string]any); ok {
			for _, item := range value {
				problems = append(problems, c.compare(each, item, name+"{}")...)
			}
			break
		}
		fields := c.properties(schema, name)
		for _, key := range slices.Sorted(maps.Keys(value)) {
			field, ok := fields[key].(map[string]any)
			if !ok {
				problems = append(problems, name+"."+key+" is not documented")
				continue
			}
			c.seen[name+"."+key] = true
			problems = append(problems, c.compare(field, value[key], name+"."+key)...)
		}
	}
	slices.Sort(problems)
	return slices.Compact(problems)
}

// unseen lists schema's documented fields that compare never met.
func (c *contract) unseen(schema map[string]any, name string, visited map[string]bool) []string {
	if schema == nil {
		return nil
	}
	schema, name = c.resolve(schema, name)
	if visited[name] {
		return nil
	}
	visited[name] = true
	if items, ok := schema["items"].(map[string]any); ok {
		return c.unseen(items, name+"[]", visited)
	}
	var missing []string
	fields := c.properties(schema, name)
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if !c.seen[name+"."+key] {
			missing = append(missing, name+"."+key)
			continue
		}
		missing = append(missing, c.unseen(fields[key].(map[string]any), name+"."+key, visited)...)
	}
	return missing
}

func (c *contract) queryParams(op map[string]any) []string {
	var names []string
	params, _ := op["parameters"].([]any)
	for _, raw := range params {
		param := raw.(map[string]any)
		if ref, ok := param["$ref"].(string); ok {
			param = c.parameters[strings.TrimPrefix(ref, "#/components/parameters/")].(map[string]any)
		}
		if param["in"] == "query" {
			names = append(names, param["name"].(string))
		}
	}
	return names
}

// bodySchema is the schema of op's request body, of whatever content type.
func (c *contract) bodySchema(op map[string]any) (map[string]any, string) {
	body, _ := op["requestBody"].(map[string]any)
	content, _ := body["content"].(map[string]any)
	for _, media := range content {
		schema, _ := media.(map[string]any)["schema"].(map[string]any)
		return c.resolve(schema, "")
	}
	return nil, ""
}

func jsonSchema(answer map[string]any) map[string]any {
	content, _ := answer["content"].(map[string]any)
	media, _ := content["application/json"].(map[string]any)
	schema, _ := media["schema"].(map[string]any)
	return schema
}

func jsonType(value any) string {
	switch value := value.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case bool:
		return "boolean"
	case float64:
		if value == math.Trunc(value) {
			return "integer"
		}
		return "number"
	case []any:
		return "array"
	default:
		return "object"
	}
}

// inputFields names the inputs a form or query struct reads.
func inputFields(form any) []string {
	if form == nil {
		return nil
	}
	var names []string
	for _, field := range reflect.VisibleFields(reflect.TypeOf(form)) {
		if name, _, _ := strings.Cut(cmp.Or(field.Tag.Get("json"), field.Tag.Get("query")), ","); name != "" && name != "-" {
			names = append(names, name)
		}
	}
	return names
}

// path fills the one parameter of a documented path with id.
func (c *contract) path(path string, id int64) string {
	if start, end := strings.Index(path, "{"), strings.Index(path, "}"); start >= 0 {
		path = path[:start] + strconv.FormatInt(id, 10) + path[end+1:]
	}
	return c.base + path
}

func firstID(t *testing.T, res *webtest.Response) int64 {
	t.Helper()
	rows := res.JSON[struct {
		Data []struct {
			ID int64 `json:"id"`
		} `json:"data"`
	}]().Data
	if len(rows) == 0 {
		t.Fatalf("an empty list: %s", res.Body)
	}
	return rows[0].ID
}

// apiOperations lists every registered route under base as "METHOD /path",
// relative to base.
func apiOperations(t *testing.T, client *laraveltest.Client, base string) map[string]bool {
	t.Helper()
	res := client.Command("route:list --json --path " + base + "/").AssertSuccessful()
	var routes []struct {
		Methods []string `json:"methods"`
		URI     string   `json:"uri"`
	}
	if err := json.Unmarshal([]byte(res.Stdout), &routes); err != nil {
		t.Fatalf("route:list --json: %v\n%s", err, res.Stdout)
	}
	ops := map[string]bool{}
	for _, route := range routes {
		path, ok := strings.CutPrefix(route.URI, base)
		if !ok {
			continue
		}
		for _, method := range route.Methods {
			if method != "HEAD" {
				ops[method+" "+path] = true
			}
		}
	}
	if len(ops) == 0 {
		t.Fatalf("route:list returned no %s routes", base)
	}
	return ops
}
