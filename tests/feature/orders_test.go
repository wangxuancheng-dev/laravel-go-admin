package feature_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/internal/queryutil"
	"app/modules/orders"
	"app/modules/payments"
)

func enableFakePayCollectMethod(t *testing.T, client *laraveltest.Client) payments.Product {
	t.Helper()
	product := seedFakePayProduct(t, client, payments.ScopeCollect)
	offering := payments.CollectMethod{Source: payments.CollectSourceLocal, SourceID: product.ID, Enabled: true}
	if err := model.Create(client.Context(), &offering); err != nil {
		t.Fatal(err)
	}
	return product
}

type placedOrder struct {
	Order struct {
		Number      string `json:"number"`
		Status      string `json:"status"`
		Amount      int64  `json:"amount"`
		AmountScale int64  `json:"amount_scale"`
		Currency    string `json:"currency"`
	} `json:"order"`
	Payment struct {
		Kind     string            `json:"kind"`
		URL      string            `json:"url"`
		Metadata map[string]string `json:"metadata"`
	} `json:"payment"`
}

func placeOrder(t *testing.T, client *laraveltest.Client, product payments.Product) placedOrder {
	t.Helper()
	placed := client.PostJSON("/api/public/v1/orders", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 25,
		"product":  map[string]any{"sku": "SKU-1", "name": "Starter pack", "quantity": 2},
		"metadata": map[string]string{"campaign": "spring", "order_id": "ignored"},
	}).AssertOK().JSON[placedOrder]()
	if placed.Payment.Metadata["campaign"] != "spring" {
		t.Fatalf("payment metadata not echoed: %#v", placed.Payment.Metadata)
	}
	if _, ok := placed.Payment.Metadata["order_id"]; ok {
		t.Fatalf("reserved metadata echoed: %#v", placed.Payment.Metadata)
	}
	return placed
}

func TestPublicCollectEchoesMetadata(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, _ := seeded(t, "admin@example.com")
	product := enableFakePayCollectMethod(t, client)

	body := client.PostJSON("/api/public/v1/payments/collect", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 10, "user_id": "u1",
		"metadata": map[string]string{"cart": "C9", "product_id": "nope"},
	}).AssertOK().JSON[map[string]any]()
	meta, _ := body["metadata"].(map[string]any)
	if meta["cart"] != "C9" {
		t.Fatalf("metadata = %#v", body["metadata"])
	}
	if _, ok := meta["product_id"]; ok {
		t.Fatalf("reserved key echoed: %#v", meta)
	}
}

func TestPublicOrderIsPaidWhenTheChannelNotifies(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, _ := seeded(t, "admin@example.com")
	product := enableFakePayCollectMethod(t, client)

	placed := placeOrder(t, client, product)
	if placed.Order.Status != orders.StatusPending || placed.Order.Amount != 2500 || placed.Order.AmountScale != 100 || placed.Order.Currency != "vnd" {
		t.Fatalf("order = %+v", placed.Order)
	}
	if placed.Payment.Kind != payments.CheckoutRedirect || placed.Payment.URL == "" {
		t.Fatalf("payment = %+v", placed.Payment)
	}

	order, err := model.Query[orders.Order]().Where("number", "=", placed.Order.Number).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if order.UserID != nil || order.PaymentID == nil {
		t.Fatalf("order = %+v", order)
	}
	client.AssertDatabaseHas("orders", db.Values{"id": order.ID, "status": "pending", "amount": int64(2500)})
	if !strings.Contains(order.Product, `"name":"`+product.Name+`"`) || !strings.Contains(order.Product, `"sku":"`+strconv.FormatInt(product.ID, 10)+`"`) {
		t.Fatalf("order product snapshot not from collect method: %s", order.Product)
	}
	client.AssertDatabaseHas("payments", db.Values{
		"id": *order.PaymentID, "source": "order", "source_id": strconv.FormatInt(order.ID, 10),
		"status": "pending", "amount": int64(2500), "currency": "vnd",
	})
	payment, err := model.Find[payments.Payment](client.Context(), *order.PaymentID)
	if err != nil {
		t.Fatal(err)
	}
	if meta := payment.Meta(); meta["order_id"] != strconv.FormatInt(order.ID, 10) || meta["order_number"] != order.Number || meta["campaign"] != "spring" {
		t.Fatalf("payment metadata = %v", meta)
	}
	// The snapshot is the collect method's product; what the visitor sent as
	// product (a name, a quantity) isn't taken.
	if got := order.Product; !strings.Contains(got, `"name":"Fake QR"`) || strings.Contains(got, "quantity") || strings.Contains(got, "Starter pack") || !strings.Contains(order.Metadata, "spring") {
		t.Fatalf("snapshot = %s / %s", order.Product, order.Metadata)
	}

	if got := publicOrderStatus(t, client, order.Number); got != "pending" {
		t.Fatalf("status = %s", got)
	}

	notify := func() {
		client.NewBrowser().Post("/payments/fakepay/notify", url.Values{
			"payment_id": {strconv.FormatInt(*order.PaymentID, 10)}, "status": {"paid"},
		}).AssertOK()
	}
	notify()
	client.AssertDatabaseHas("orders", db.Values{"id": order.ID, "status": "paid"})
	client.AssertDatabaseHas("payments", db.Values{"id": *order.PaymentID, "status": "paid"})
	paid, err := model.Find[orders.Order](client.Context(), order.ID)
	if err != nil {
		t.Fatal(err)
	}
	if paid.PaidAt == nil {
		t.Fatal("paid order has no paid_at")
	}
	notify() // a repeated callback changes nothing
	client.AssertDatabaseHas("orders", db.Values{"id": order.ID, "status": "paid"})

	if got := publicOrderStatus(t, client, order.Number); got != "paid" {
		t.Fatalf("status = %s", got)
	}
}

func TestOrderFailsWhenThePaymentFails(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, _ := seeded(t, "admin@example.com")
	product := enableFakePayCollectMethod(t, client)
	placed := placeOrder(t, client, product)
	order, err := model.Query[orders.Order]().Where("number", "=", placed.Order.Number).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	client.NewBrowser().Post("/payments/fakepay/notify", url.Values{
		"payment_id": {strconv.FormatInt(*order.PaymentID, 10)}, "status": {"failed"},
	}).AssertOK()
	client.AssertDatabaseHas("orders", db.Values{"id": order.ID, "status": "failed"})
}

func TestPublicOrderNeedsAnEnabledMethod(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, _ := seeded(t, "admin@example.com")
	product := seedFakePayProduct(t, client, payments.ScopeCollect) // no collect method

	client.PostJSON("/api/public/v1/orders", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 25,
		"product": map[string]any{"name": "Starter pack"},
	}).AssertInvalid("source_id")
	client.PostJSON("/api/public/v1/orders", map[string]any{
		"source": "local", "source_id": product.ID, "amount": 0,
		"product": map[string]any{},
	}).AssertInvalid("amount")

	if n, err := model.Query[orders.Order]().Count(client.Context()); err != nil || n != 0 {
		t.Fatalf("orders = %d, %v", n, err)
	}
	client.GetJSON("/api/public/v1/orders/missing").AssertNotFound()
}

func TestOrderAmountMismatchIsNotMarkedPaid(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, _ := seeded(t, "admin@example.com")
	product := enableFakePayCollectMethod(t, client)
	placed := placeOrder(t, client, product)
	order, err := model.Query[orders.Order]().Where("number", "=", placed.Order.Number).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.Query[payments.Payment]().Where("id", "=", *order.PaymentID).
		Update(client.Context(), db.Values{"amount": int64(1)}); err != nil {
		t.Fatal(err)
	}

	client.NewBrowser().Post("/payments/fakepay/notify", url.Values{
		"payment_id": {strconv.FormatInt(*order.PaymentID, 10)}, "status": {"paid"},
	}).AssertOK()
	client.AssertDatabaseHas("orders", db.Values{"id": order.ID, "status": "pending"})
}

func TestAdminListsAndCancelsOrders(t *testing.T) {
	t.Parallel()
	registerFakePay()
	client, admin := seeded(t, "admin@example.com")
	product := enableFakePayCollectMethod(t, client)
	pending := placeOrder(t, client, product)
	paidOrder := placeOrder(t, client, product)

	byNumber := func(number string) orders.Order {
		o, err := model.Query[orders.Order]().Where("number", "=", number).First(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	toPay := byNumber(paidOrder.Order.Number)
	client.NewBrowser().Post("/payments/fakepay/notify", url.Values{
		"payment_id": {strconv.FormatInt(*toPay.PaymentID, 10)}, "status": {"paid"},
	}).AssertOK()

	as := client.ActingAs(&admin)
	as.Get("/admin/orders").AssertOK().
		AssertInertia("admin/orders/Index").
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("orders.data", 2) })
	as.Get("/admin/orders?status=paid").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) { props.Count("orders.data", 1) }).
		AssertProp("orders.data.0.number", paidOrder.Order.Number)
	as.Get("/admin/orders?q="+pending.Order.Number[:8]).AssertOK().
		AssertProp("orders.data.0.number", pending.Order.Number)

	open := byNumber(pending.Order.Number)
	as.Post("/admin/orders/"+strconv.FormatInt(open.ID, 10)+"/cancel", nil).AssertRedirect("/admin/orders")
	client.AssertDatabaseHas("orders", db.Values{"id": open.ID, "status": "cancelled"})

	as.Post("/admin/orders/"+strconv.FormatInt(toPay.ID, 10)+"/cancel", nil).AssertRedirect("/admin/orders")
	client.AssertDatabaseHas("orders", db.Values{"id": toPay.ID, "status": "paid"})

	viewer := userWith(t, client, "viewer@example.com", "orders.view")
	client.ActingAs(&viewer).Get("/admin/orders").AssertOK()
	client.ActingAs(&viewer).Post("/admin/orders/"+strconv.FormatInt(open.ID, 10)+"/cancel", nil).AssertForbidden()

	other := userWith(t, client, "other@example.com", "articles.view")
	client.ActingAs(&other).Get("/admin/orders").AssertForbidden()
}

func TestAdminOrdersPageByCursorAndCountTheirFilter(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	for i := range 40 {
		status := orders.StatusPaid
		if i%2 == 1 {
			status = orders.StatusPending
		}
		order := orders.Order{Number: fmt.Sprintf("T%04d", i), Currency: "cny", Status: status}
		if err := model.Create(client.Context(), &order); err != nil {
			t.Fatal(err)
		}
	}
	as := client.ActingAs(&admin)

	as.Get("/admin/orders").AssertOK().AssertDeferred("total").
		LoadDeferredProps().AssertProp("total", 40)
	as.Get("/admin/orders?status=pending&q=T001").AssertOK().
		LoadDeferredProps().AssertProp("total", 5)

	first := as.Get("/admin/orders?status=paid").AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("orders.data", 15)
			props.Missing("orders.total")
			props.Equals("orders.data.0.number", "T0038")
			props.Where[string]("orders.next_page_url", func(next string) bool {
				return strings.Contains(next, "status=paid") && strings.Contains(next, "cursor=")
			})
		})

	next := first.Prop[string]("orders.next_page_url")
	as.Get(next).AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Count("orders.data", 5)
			props.Equals("orders.data.0.number", "T0008")
			props.Equals("orders.data.4.status", orders.StatusPaid)
			props.Equals("orders.next_page_url", nil)
		})

	// The browser keeps the first page's count under a key for its filters:
	// later pages reuse it, while the first page and other filters count again.
	const kept = "orders.total?status=paid"
	if !counts(t, as, "/admin/orders?status=paid", kept) {
		t.Error("the first page reused a kept count")
	}
	if counts(t, as, next, kept) {
		t.Error("a later page counted again although the browser kept the count")
	}
	if !counts(t, as, "/admin/orders?status=pending", kept) {
		t.Error("another filter reused the count kept for status=paid")
	}
}

func TestCountUpToStopsAtItsLimit(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	for i := range 12 {
		order := orders.Order{Number: fmt.Sprintf("C%04d", i), Currency: "cny"}
		if err := model.Create(client.Context(), &order); err != nil {
			t.Fatal(err)
		}
	}
	ctx := client.Context()
	for _, tc := range []struct {
		limit int
		want  queryutil.Capped
	}{
		{10, queryutil.Capped{Count: 10, More: true}},
		{12, queryutil.Capped{Count: 12}},
		{20, queryutil.Capped{Count: 12}},
	} {
		got, err := queryutil.CountUpTo(ctx, model.Query[orders.Order](), tc.limit)
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("CountUpTo(limit %d) = %+v, want %+v", tc.limit, got, tc.want)
		}
	}
}

// counts makes an Inertia visit by a browser that holds the once prop kept,
// and reports whether the page asks it to load the order count.
func counts(t *testing.T, as *laraveltest.Client, path, kept string) bool {
	t.Helper()
	var full struct {
		Version string `json:"version"`
	}
	match := regexp.MustCompile(`(?s)data-page[^>]*>(.*?)</script>`).FindStringSubmatch(as.Get(path).Body)
	if match == nil {
		t.Fatalf("%s: no Inertia page", path)
	}
	if err := json.Unmarshal([]byte(match[1]), &full); err != nil {
		t.Fatal(err)
	}
	res := as.WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", full.Version).
		WithHeader("X-Inertia-Except-Once-Props", kept).
		Get(path).AssertOK()
	var page struct {
		DeferredProps map[string][]string `json:"deferredProps"`
	}
	if err := json.Unmarshal([]byte(res.Body), &page); err != nil {
		t.Fatalf("%s: %v: %s", path, err, res.Body)
	}
	return slices.Contains(page.DeferredProps["default"], "total")
}

func publicOrderStatus(t *testing.T, client *laraveltest.Client, number string) string {
	t.Helper()
	body := client.GetJSON("/api/public/v1/orders/" + number).AssertOK().JSON[struct {
		Order struct {
			Status string `json:"status"`
		} `json:"order"`
	}]()
	return body.Order.Status
}
