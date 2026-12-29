package push

import (
	"context"
	"errors"

	"go.laravel.com/crypt"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	pushplugin "plugins/push"

	"app/internal/i18n"
	"app/internal/module"
	"app/modules/settings"
	"app/oplog"
)

// The keys and secrets are encrypted with APP_KEY.
const (
	keyAPNsBundle  = "push_apns_bundle_id"
	keyAPNsTeam    = "push_apns_team_id"
	keyAPNsKeyID   = "push_apns_key_id"
	keyAPNsKey     = "push_apns_key"
	keyFCMProject  = "push_fcm_project_id"
	keyFCMAccount  = "push_fcm_service_account"
	keyJPushAppKey = "push_jpush_app_key"
	keyJPushSecret = "push_jpush_master_secret"
)

// Accounts is the workspace's push accounts as Settings show them: secrets
// never leave the server.
type Accounts struct {
	APNsBundleID   string `json:"apns_bundle_id"`
	APNsTeamID     string `json:"apns_team_id"`
	APNsKeyID      string `json:"apns_key_id"`
	HasAPNsKey     bool   `json:"has_apns_key"`
	FCMProjectID   string `json:"fcm_project_id"`
	HasFCMAccount  bool   `json:"has_fcm_account"`
	JPushAppKey    string `json:"jpush_app_key"`
	HasJPushSecret bool   `json:"has_jpush_secret"`
}

func accountsOf(values map[string]string) Accounts {
	return Accounts{
		APNsBundleID: values[keyAPNsBundle], APNsTeamID: values[keyAPNsTeam], APNsKeyID: values[keyAPNsKeyID],
		HasAPNsKey:   values[keyAPNsKey] != "",
		FCMProjectID: values[keyFCMProject], HasFCMAccount: values[keyFCMAccount] != "",
		JPushAppKey: values[keyJPushAppKey], HasJPushSecret: values[keyJPushSecret] != "",
	}
}

// send delivers m through the workspace's account with provider; without one
// it does nothing.
func send(ctx context.Context, provider, token string, m module.PushMessage) error {
	values, err := settings.Map(ctx)
	if err != nil {
		return err
	}
	sealed := map[string]string{
		pushplugin.APNs: values[keyAPNsKey], pushplugin.FCM: values[keyFCMAccount], pushplugin.JPush: values[keyJPushSecret],
	}[provider]
	if sealed == "" {
		return nil
	}
	secret, err := crypt.DecryptString(ctx, sealed)
	if err != nil {
		return err
	}
	message := pushplugin.Message(m)
	switch provider {
	case pushplugin.APNs:
		err = pushplugin.SendAPNs(ctx, pushplugin.APNsConfig{
			Key: secret, KeyID: values[keyAPNsKeyID], TeamID: values[keyAPNsTeam], BundleID: values[keyAPNsBundle],
		}, token, message)
	case pushplugin.FCM:
		var account pushplugin.FCMAccount
		if account, err = pushplugin.ParseFCMAccount(secret); err == nil {
			err = pushplugin.SendFCM(ctx, account, token, message)
		}
	case pushplugin.JPush:
		err = pushplugin.SendJPush(ctx, pushplugin.JPushConfig{AppKey: values[keyJPushAppKey], MasterSecret: secret}, token, message)
	}
	if errors.Is(err, pushplugin.ErrGone) {
		return module.ErrPushGone
	}
	return err
}

// AccountsForm keeps a saved secret when its field is empty, and forgets an
// account whose bundle ID, project or app key is cleared. The secrets' fields
// are named so the operation log redacts them (oplog.DefaultRedactKeys).
type AccountsForm struct {
	APNsBundleID string `json:"apns_bundle_id"`
	APNsTeamID   string `json:"apns_team_id"`
	APNsKeyID    string `json:"apns_key_id"`
	APNsKey      string `json:"apns_private_key"`
	FCMProjectID string `json:"fcm_project_id"`
	FCMAccount   string `json:"fcm_private_key"`
	JPushAppKey  string `json:"jpush_app_key"`
	JPushSecret  string `json:"jpush_secret"`
}

func (f *AccountsForm) Rules() validation.Rules {
	fields := []validation.FieldRules{
		rule.Field(&f.APNsBundleID, rule.Max(200)),
		rule.Field(&f.APNsTeamID, rule.Max(20)),
		rule.Field(&f.APNsKeyID, rule.Max(20)),
		rule.Field(&f.APNsKey, rule.Max(2000), rule.Func(validAPNsKey)),
		rule.Field(&f.FCMProjectID, rule.Max(100)),
		rule.Field(&f.FCMAccount, rule.Max(10_000), rule.Func(f.validFCMAccount)),
		rule.Field(&f.JPushAppKey, rule.Max(100)),
		rule.Field(&f.JPushSecret, rule.Max(100)),
	}
	if f.APNsBundleID != "" {
		fields = append(fields, rule.Field(&f.APNsTeamID, rule.Required), rule.Field(&f.APNsKeyID, rule.Required))
	}
	return validation.For(f, fields...)
}

func validAPNsKey(_ context.Context, field validation.Field) error {
	if value := field.String(); value != "" && (pushplugin.APNsConfig{Key: value}).Check() != nil {
		return field.Fail("Paste the whole .p8 file Apple gave you, its BEGIN and END lines included.")
	}
	return nil
}

func (f *AccountsForm) validFCMAccount(_ context.Context, field validation.Field) error {
	value := field.String()
	if value == "" {
		return nil
	}
	account, err := pushplugin.ParseFCMAccount(value)
	if err != nil {
		return field.Fail("Paste the whole JSON file of a Firebase service account.")
	}
	if account.ProjectID != f.FCMProjectID {
		return field.Fail("This service account belongs to another Firebase project.")
	}
	return nil
}

func UpdateAccounts(r *web.Request) *web.Response {
	form, err := r.Validate[AccountsForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := settings.Map(r)
	if err != nil {
		return web.Fail(err)
	}
	values := map[string]string{
		keyAPNsBundle: form.APNsBundleID, keyAPNsTeam: form.APNsTeamID, keyAPNsKeyID: form.APNsKeyID,
		keyFCMProject: form.FCMProjectID, keyJPushAppKey: form.JPushAppKey,
	}
	for _, s := range []struct{ account, key, field, given string }{
		{form.APNsBundleID, keyAPNsKey, "apns_private_key", form.APNsKey},
		{form.FCMProjectID, keyFCMAccount, "fcm_private_key", form.FCMAccount},
		{form.JPushAppKey, keyJPushSecret, "jpush_secret", form.JPushSecret},
	} {
		switch {
		case s.account == "":
			values[s.key] = ""
		case s.given != "":
			if values[s.key], err = crypt.EncryptString(r, s.given); err != nil {
				return web.Fail(err)
			}
		case before[s.key] == "":
			return i18n.Invalid(r, s.field, "Enter the key of this account.")
		}
	}
	// The saved service account signs in to its own project, whatever this says.
	if form.FCMAccount == "" && form.FCMProjectID != "" && form.FCMProjectID != before[keyFCMProject] {
		return i18n.Invalid(r, "fcm_private_key", "Paste the service account of the new project.")
	}
	if err := settings.PutMany(r, values); err != nil {
		return web.Fail(err)
	}
	after, err := settings.Map(r)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, accountChanges(accountsOf(before)), accountChanges(accountsOf(after)))
	i18n.Flash(r, "status", "App push accounts saved.")
	return web.RedirectRoute("settings.edit")
}

func accountChanges(a Accounts) map[string]any {
	return map[string]any{
		keyAPNsBundle: a.APNsBundleID, keyAPNsTeam: a.APNsTeamID, keyAPNsKeyID: a.APNsKeyID, "push_apns_key_set": a.HasAPNsKey,
		keyFCMProject: a.FCMProjectID, "push_fcm_service_account_set": a.HasFCMAccount,
		keyJPushAppKey: a.JPushAppKey, "push_jpush_master_secret_set": a.HasJPushSecret,
	}
}

var accountsSection = module.Section{
	Page:  "settings",
	Label: "App push",
	Props: func(r *web.Request) (any, error) {
		values, err := settings.Map(r)
		if err != nil {
			return nil, err
		}
		return map[string]any{"accounts": accountsOf(values)}, nil
	},
}
