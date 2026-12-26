package ocean_test

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/modules/payments"
	"app/modules/wallet"
	"app/tests"
	oceanplugin "plugins/ocean"
)

// withdrawal is a request of 40 out of a balance of 100, to pay through Ocean.
type withdrawal struct {
	client    *laraveltest.Client
	platform  context.Context
	tenant    context.Context
	id        int64
	productID int64
}

func newWithdrawal(t *testing.T) withdrawal {
	t.Helper()
	client, _ := tests.Seeded(t, "admin@example.com", tests.TenancyOn, tests.TenantStorage(t))
	t.Cleanup(func() { _ = tenancy.PoolFrom(client.Context()).CloseAll() })
	acme := tests.ProvisionAcme(t, client)
	w := withdrawal{client: client, platform: tenancy.Platform(client.Context())}
	var err error
	if w.tenant, err = tenancy.Enter(client.Context(), acme); err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(w.tenant, wallet.Posting{Currency: "VND", Scale: 1, Amount: 100, Key: "seed"}); err != nil {
		t.Fatal(err)
	}
	_, product := seedLocalCollectProduct(t, client)
	if err := model.Update(w.platform, &product, db.Values{"direction": payments.DirectionPayout, "account_type": "BANK"}); err != nil {
		t.Fatal(err)
	}
	row := wallet.WithdrawalRequest{
		TenantID: acme.ID, TenantCode: acme.Code, Currency: "VND", Scale: 1, Amount: 40,
		BankCode: "VN_VCB", AccountName: "Owner", AccountNo: crypt.NewEncrypted("970436"), Status: wallet.WithdrawalPending,
	}
	if err := model.Create(w.platform, &row); err != nil {
		t.Fatal(err)
	}
	w.id, w.productID = row.ID, product.ID
	return w
}

func (w withdrawal) approve() error {
	return wallet.ApproveWithdrawal(w.platform, w.id, "ops", "", &w.productID)
}

func (w withdrawal) want(t *testing.T, status string, balance int64) {
	t.Helper()
	row, err := model.Find[wallet.WithdrawalRequest](w.platform, w.id)
	if err != nil {
		t.Fatal(err)
	}
	account, err := model.Query[wallet.Account]().Where("currency", "=", "VND").First(w.tenant)
	if err != nil {
		t.Fatal(err)
	}
	if row.Status != status || account.Balance != balance {
		t.Fatalf("withdrawal is %s with %d left, want %s with %d", row.Status, account.Balance, status, balance)
	}
}

func (w withdrawal) payout(t *testing.T) payments.Payout {
	t.Helper()
	payout, err := model.Query[payments.Payout]().OrderByDesc("id").First(w.platform)
	if err != nil {
		t.Fatal(err)
	}
	return payout
}

// sentForm is the payout order the app sent.
func sentForm(t *testing.T, fake *httpclienttest.Fake) url.Values {
	t.Helper()
	form, err := url.ParseQuery(string(fake.Sent()[0].Body))
	if err != nil {
		t.Fatal(err)
	}
	return form
}

func TestAnUnansweredPayoutKeepsTheMoneyHeldUntilTheChannelSettlesIt(t *testing.T) {
	w := newWithdrawal(t)
	fake := fakeOceanHTTP(t, w.client).
		Respond("ocean.test/api/v1/merchant/payout/create", httpclienttest.Status(http.StatusGatewayTimeout)).
		Respond("ocean.test/api/v1/merchant/payout/status*", httpclienttest.JSON(map[string]any{
			"errorCode": "SUCCEED", "data": map[string]any{"paymentSn": "OUT-1", "status": "PAID"},
		}))

	if err := w.approve(); err != nil {
		t.Fatal(err)
	}
	w.want(t, wallet.WithdrawalApproved, 60)

	created := sentForm(t, fake)
	sn := created.Get("merchantPaymentSn")
	if !regexp.MustCompile(`^O\d+T\d+$`).MatchString(sn) {
		t.Fatalf("order number %q doesn't tell workspaces sharing a merchant apart", sn)
	}
	if !strings.HasSuffix(created.Get("callbackUrl"), "/payments/ocean/payout/notify") {
		t.Fatalf("callback = %q", created.Get("callbackUrl"))
	}

	res, err := payments.ReconcilePayouts(w.platform, 0, 10)
	if err != nil || res.Updated != 1 {
		t.Fatalf("reconcile = %+v, %v", res, err)
	}
	if asked := fake.Sent()[1]; !strings.Contains(string(asked.Body), "merchantPaymentSn="+sn) {
		t.Fatalf("asked about %s, not %s", asked.Body, sn)
	}
	if payout := w.payout(t); payout.Status != payments.PayoutSucceed || payout.ProviderRef == nil || *payout.ProviderRef != "OUT-1" {
		t.Fatalf("payout = %+v", payout)
	}
	w.want(t, wallet.WithdrawalApproved, 60)
}

func TestARefusedPayoutReturnsTheMoneyAtOnce(t *testing.T) {
	w := newWithdrawal(t)
	fakeOceanHTTP(t, w.client).Respond("ocean.test/*", httpclienttest.JSON(map[string]any{
		"errorCode": "ACCOUNT_INVALID", "message": "bad account",
	}))

	if err := w.approve(); err == nil {
		t.Fatal("want the channel's refusal")
	}
	if payout := w.payout(t); payout.Status != payments.PayoutFailed {
		t.Fatalf("payout = %+v", payout)
	}
	w.want(t, wallet.WithdrawalPending, 100)
}

func TestAnOperatorSettlesAPayoutTheChannelNeverAnswersAbout(t *testing.T) {
	w := newWithdrawal(t)
	fakeOceanHTTP(t, w.client).Respond("ocean.test/*", httpclienttest.Status(http.StatusBadGateway))
	if err := w.approve(); err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(w.payout(t).ID, 10)

	w.client.Command("payout:settle " + id + " paid").AssertFailed()
	w.want(t, wallet.WithdrawalApproved, 60)
	w.client.Command("payout:settle " + id + " failed").AssertSuccessful()
	w.want(t, wallet.WithdrawalPending, 100)
}

func TestThePayoutCallbackSettlesAPayoutByItsOrderNumber(t *testing.T) {
	w := newWithdrawal(t)
	fake := fakeOceanHTTP(t, w.client).Respond("ocean.test/*", httpclienttest.JSON(map[string]any{
		"errorCode": "SUCCEED", "data": map[string]any{"paymentSn": "OUT-2"},
	}))
	if err := w.approve(); err != nil {
		t.Fatal(err)
	}
	form := map[string]string{
		"merchantPaymentSn": sentForm(t, fake).Get("merchantPaymentSn"), "paymentSn": "OUT-2", "status": "FAILED",
	}
	form["sign"] = oceanplugin.SignSortedMD5(form, "sekrit")
	post := url.Values{}
	for k, v := range form {
		post.Set(k, v)
	}

	callback, err := url.Parse(sentForm(t, fake).Get("callbackUrl"))
	if err != nil {
		t.Fatal(err)
	}
	w.client.NewBrowser().Post(callback.String(), post).AssertOK()
	w.want(t, wallet.WithdrawalPending, 100)
}
