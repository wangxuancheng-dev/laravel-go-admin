package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/tenancy"
	"app/models"
	"app/modules/members"
	"app/modules/privacy"
	"app/modules/settings"
	"app/modules/support"
	"app/modules/wallet"
	"app/tests"
)

var maskAll = map[string]any{"phone": true, "email": true, "account": true, "exempt": []int64{}}

func TestAWorkspaceMasksItsMembersContactsOnceItAsksTo(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	as := client.ActingAs(&admin)
	member := create(t, ctx, &members.Member{Name: "Jane", Phone: "13812345678", Email: "jane@example.com", Status: members.StatusActive})
	path := fmt.Sprintf("/admin/members/%d", member.ID)
	reveal := map[string]any{"type": "member", "id": member.ID, "field": "phone"}

	as.Get("/admin/members").AssertProp("items.data.0.phone", "13812345678").AssertProp("masked", false)
	settingsOnly := tests.UserWith(t, client, "settings@example.com", "settings.manage")
	client.ActingAs(&settingsOnly).PutJSON("/admin/settings/privacy", maskAll).AssertForbidden()
	client.ActingAs(&admin).PutJSON("/admin/settings/privacy", maskAll).AssertRedirect("/admin/settings")

	as.Get("/admin/members").AssertProp("items.data.0.phone", "138****5678").AssertProp("items.data.0.email", "j****@example.com").
		AssertDontSee("13812345678").AssertDontSee("jane@example.com")
	// A prefix would spell the hidden digits out one search at a time.
	as.Get("/admin/members?q=1381").AssertPropCount("items.data", 0)
	as.Get("/admin/members?q=13812345678").AssertPropCount("items.data", 1)
	as.Get("/admin/members?q=Ja").AssertPropCount("items.data", 1)

	// The edit form sends back the mask it was filled with.
	as.PutJSON(path, map[string]any{"name": "Jane Doe", "phone": "138****5678", "email": "new@example.com", "status": "active"}).AssertRedirect("/admin/members")
	client.AssertDatabaseHas("members", db.Values{"id": member.ID, "name": "Jane Doe", "phone": "13812345678", "email": "new@example.com"})
	logged, err := db.Table("operation_logs").WhereContains("changes", "new@example.com").Count(ctx)
	if err != nil || logged != 0 {
		t.Errorf("the operation log kept the email in %d entries, %v", logged, err)
	}

	as.PostJSON("/admin/privacy/reveals", reveal).AssertOK().AssertSee("13812345678")
	client.AssertDatabaseHas("security_logs", db.Values{"event": "personal_data.revealed", "user_id": admin.ID})
	viewer := tests.UserWith(t, client, "viewer@example.com", "members.view")
	client.ActingAs(&viewer).PostJSON("/admin/privacy/reveals", reveal).AssertForbidden()
	revealer := tests.UserWith(t, client, "revealer@example.com", "privacy.reveal")
	client.ActingAs(&revealer).PostJSON("/admin/privacy/reveals", reveal).AssertForbidden()
	client.AssertDatabaseCount("security_logs", 1)
}

func TestTheAPIMasksUnlessTheCallerMayReveal(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com")
	ctx := client.Context()
	member := create(t, ctx, &members.Member{Name: "Jane", Phone: "13812345678", Email: "jane@example.com", Status: members.StatusActive})
	if err := settings.Put(ctx, privacy.KeyPrivacy, `{"phone":true,"email":true,"account":true}`); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/v1/members/%d", member.ID)
	tests.UserWith(t, client, "manager@example.com", "members.view", "members.manage")
	tests.UserWith(t, client, "trusted@example.com", "members.view", "privacy.reveal")

	manager := apiToken(t, client, "manager@example.com", "Password123")
	manager.Get(path).AssertOK().AssertSee("138****5678").AssertDontSee("13812345678").AssertDontSee("jane@")
	manager.Get("/api/v1/members").AssertOK().AssertDontSee("13812345678")
	manager.PutJSON(path, map[string]any{"name": "Jane", "phone": "138****5678", "email": "j****@example.com", "status": "active"}).
		AssertOK().AssertDontSee("13812345678")
	client.AssertDatabaseHas("members", db.Values{"id": member.ID, "phone": "13812345678", "email": "jane@example.com"})
	apiToken(t, client, "trusted@example.com", "Password123").Get(path).AssertOK().AssertSee("13812345678")
}

func TestTheSupportDeskMasksItsVisitors(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	if err := settings.Put(ctx, privacy.KeyPrivacy, `{"phone":true,"email":true,"account":true}`); err != nil {
		t.Fatal(err)
	}
	member := create(t, ctx, &members.Member{Name: "Jane", Phone: "13812345678", Email: "jane@example.com", Status: members.StatusActive})
	chat := create(t, ctx, &support.Conversation{VisitorName: "Jane", VisitorEmail: "jane@example.com", VisitorLanguage: "en", RequesterID: &member.ID, Status: support.StatusOpen})
	as := client.ActingAs(&admin)

	as.Get(fmt.Sprintf("/admin/support/chats/%d?tab=open", chat.ID)).AssertOK().
		AssertProp("conversation.visitor_email", "j****@example.com").AssertProp("about.member.phone", "138****5678").
		AssertDontSee("jane@example.com").AssertDontSee("13812345678")
	as.Get("/admin/support/chats?tab=open&q=jane@").AssertPropCount("conversations", 0)
	as.Get("/admin/support/chats?tab=open&q=jane@example.com").AssertPropCount("conversations", 1)
	as.PostJSON("/admin/privacy/reveals", map[string]any{"type": "support_chat", "id": chat.ID, "field": "member_phone"}).
		AssertOK().AssertSee("13812345678")
}

func TestTheWalletMasksBankAccountsButPaysTheRealOnes(t *testing.T) {
	t.Parallel()
	client, _ := seeded(t, "admin@example.com", tenancyOn, tenantStorage(t))
	acme := provisionAcme(t, client)
	owner := acmeOwner(t, client)
	ctx, err := tenancy.Enter(client.Context(), acme)
	if err != nil {
		t.Fatal(err)
	}
	if err := settings.Put(ctx, privacy.KeyPrivacy, `{"phone":true,"email":true,"account":true}`); err != nil {
		t.Fatal(err)
	}
	if _, err := wallet.Credit(ctx, wallet.Posting{Currency: "VND", Scale: 1, Amount: 1000, Key: "seed"}); err != nil {
		t.Fatal(err)
	}
	form := map[string]any{"label": "Payroll", "bank_code": "VN_VCB", "currency": "VND", "account_name": "Owner", "account_no": "6222021234567890"}
	owner.PostJSON(acmeURL+"/admin/wallet/accounts", form).AssertRedirect("/admin/wallet")
	account, err := model.Query[wallet.PayoutAccount]().First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	form["label"], form["account_no"] = "Salaries", "****7890"
	owner.PutJSON(fmt.Sprintf("%s/admin/wallet/accounts/%d", acmeURL, account.ID), form).AssertRedirect("/admin/wallet")
	owner.PostJSON(acmeURL+"/admin/wallet/withdrawals", map[string]any{"currency": "VND", "scale": 1, "amount": 10, "payout_account_id": account.ID}).
		AssertRedirect("/admin/wallet")

	platform := tenancy.Platform(client.Context())
	row, err := model.Query[wallet.WithdrawalRequest]().First(platform)
	if err != nil {
		t.Fatal(err)
	}
	if row.AccountNo.Value != "6222021234567890" {
		t.Fatalf("the withdrawal pays %q", row.AccountNo.Value)
	}
	owner.Get(acmeURL+"/admin/wallet").AssertOK().AssertProp("payout_accounts.0.account_no", "****7890").
		AssertProp("withdrawals.0.account_no", "****7890").AssertDontSee("6222021234567890")
	reveal := map[string]any{"type": "withdrawal", "id": row.ID, "field": "account_no"}
	owner.PostJSON(acmeURL+"/admin/privacy/reveals", reveal).AssertOK().AssertSee("6222021234567890")

	// Withdrawals share the platform's table: another tenant's stays out of reach.
	theirs := create(t, platform, &wallet.WithdrawalRequest{TenantID: acme.ID + 1, TenantCode: "other", Currency: "VND", Amount: 10, Status: wallet.WithdrawalPending})
	reveal["id"] = theirs.ID
	owner.PostJSON(acmeURL+"/admin/privacy/reveals", reveal).AssertNotFound()
}

func TestAWorkspacePicksWhatIsMaskedAndForWhom(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()
	member := create(t, ctx, &members.Member{Name: "Jane", Phone: "13812345678", Email: "jane@example.com", Status: members.StatusActive})
	trusted := tests.UserWith(t, client, "trusted@example.com", "members.view")
	viewer := tests.UserWith(t, client, "viewer@example.com", "members.view", "settings.view")

	client.ActingAs(&admin).PutJSON("/admin/settings/privacy", map[string]any{"phone": true, "exempt": []int64{9999}}).AssertInvalid("exempt")
	client.ActingAs(&admin).PutJSON("/admin/settings/privacy", map[string]any{"phone": true, "exempt": []int64{trusted.ID}}).AssertRedirect("/admin/settings")

	// Being an administrator is not enough to be left out of masking.
	for _, user := range []*models.User{&admin, &viewer} {
		client.ActingAs(user).Get("/admin/members").AssertProp("items.data.0.phone", "138****5678").AssertProp("items.data.0.email", "jane@example.com")
	}
	as := client.ActingAs(&trusted)
	as.Get("/admin/members?q=1381").AssertPropCount("items.data", 1).AssertProp("items.data.0.phone", "13812345678").AssertProp("masked", false)
	// A token goes by its permissions alone, so one without the scope stays masked.
	apiToken(t, client, "trusted@example.com", "Password123").Get(fmt.Sprintf("/api/v1/members/%d", member.ID)).AssertOK().AssertSee("138****5678")

	accounts := func(user *models.User) int {
		t.Helper()
		props := tests.Section(t, client.ActingAs(user).Get("/admin/settings").AssertOK(), "privacy")
		return len(props["accounts"].([]any))
	}
	if got := accounts(&viewer); got != 1 {
		t.Errorf("someone who can't change the list sees %d accounts, want the 1 on it", got)
	}
	if got := accounts(&admin); got < 3 {
		t.Errorf("the administrator picks from %d accounts", got)
	}
}
