package settings

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/inertia"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/oplog"
	"plugins/feishu"
)

const (
	KeyFeishuLoginRegion = "feishu_login_region"
	KeyFeishuLoginAppID  = "feishu_login_app_id"
	// KeyFeishuLoginSecret holds the app secret encrypted with APP_KEY.
	KeyFeishuLoginSecret = "feishu_login_secret"
	// KeyFeishuLoginTenantKeys lists the trusted organizations, comma-separated.
	KeyFeishuLoginTenantKeys = "feishu_login_tenant_keys"
)

// FeishuLogin is the workspace's own Feishu app for "Continue with Feishu".
// Its people sign in through it, and only its organizations' email addresses
// are trusted, so one workspace can't vouch for another's users.
type FeishuLogin struct {
	Region     string   `json:"region"`
	AppID      string   `json:"app_id"`
	HasSecret  bool     `json:"has_secret"`
	TenantKeys []string `json:"tenant_keys"`
}

// LoadFeishuLoginConfig returns the workspace's Feishu app; ok is false until
// both its ID and secret are saved.
func LoadFeishuLoginConfig(ctx context.Context) (cfg feishu.Config, ok bool, err error) {
	values, err := Map(ctx)
	if err != nil {
		return feishu.Config{}, false, err
	}
	login := feishuLoginFrom(values)
	if login.AppID == "" || !login.HasSecret {
		return feishu.Config{}, false, nil
	}
	secret, err := crypt.DecryptString(ctx, values[KeyFeishuLoginSecret])
	if err != nil {
		return feishu.Config{}, false, err
	}
	return feishu.Config{
		Region:       login.Region,
		ClientID:     login.AppID,
		ClientSecret: secret,
		TenantKeys:   login.TenantKeys,
	}, true, nil
}

// LoadFeishuLogin returns the workspace's Feishu app as its form shows it.
func LoadFeishuLogin(ctx context.Context) (FeishuLogin, error) {
	values, err := Map(ctx)
	if err != nil {
		return FeishuLogin{}, err
	}
	return feishuLoginFrom(values), nil
}

func feishuLoginFrom(values map[string]string) FeishuLogin {
	region := values[KeyFeishuLoginRegion]
	if region == "" {
		region = feishu.Regions[0]
	}
	return FeishuLogin{
		Region:     region,
		AppID:      values[KeyFeishuLoginAppID],
		HasSecret:  values[KeyFeishuLoginSecret] != "",
		TenantKeys: tenantKeys(values[KeyFeishuLoginTenantKeys]),
	}
}

func tenantKeys(value string) []string {
	keys := []string{}
	for key := range strings.FieldsFuncSeq(value, func(r rune) bool { return r == ',' || r == '\n' || r == ' ' }) {
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	return keys
}

// FeishuLoginForm leaves the saved secret alone when AppSecret is empty, so
// the page never has to send it back. An empty AppID turns the login off.
type FeishuLoginForm struct {
	Region     string `json:"region"`
	AppID      string `json:"app_id"`
	AppSecret  string `json:"app_secret"`
	TenantKeys string `json:"tenant_keys"`
}

func (f *FeishuLoginForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Region, rule.Required, rule.In(feishu.Regions...)),
		rule.Field(&f.AppID, rule.Max(100)),
		rule.Field(&f.AppSecret, rule.Max(200)),
		rule.Field(&f.TenantKeys, rule.Max(1000)),
	)
}

func saveFeishuLogin(ctx context.Context, form *FeishuLoginForm) error {
	values := map[string]string{
		KeyFeishuLoginRegion:     form.Region,
		KeyFeishuLoginAppID:      form.AppID,
		KeyFeishuLoginTenantKeys: strings.Join(tenantKeys(form.TenantKeys), ","),
	}
	switch {
	case form.AppID == "":
		values[KeyFeishuLoginSecret] = ""
	case form.AppSecret != "":
		sealed, err := crypt.EncryptString(ctx, form.AppSecret)
		if err != nil {
			return err
		}
		values[KeyFeishuLoginSecret] = sealed
	}
	return PutMany(ctx, values)
}

func UpdateFeishuLogin(r *web.Request) *web.Response {
	form, err := r.Validate[FeishuLoginForm]()
	if err != nil {
		return web.Fail(err)
	}
	before, err := LoadFeishuLogin(r)
	if err != nil {
		return web.Fail(err)
	}
	if form.AppID != "" && form.AppSecret == "" && (!before.HasSecret || before.AppID != form.AppID) {
		return web.Fail(&web.InputError{Fields: validation.Errors{{Field: "app_secret", Messages: []string{"Enter the app secret."}}}})
	}
	if err := saveFeishuLogin(r, &form); err != nil {
		return web.Fail(err)
	}
	after, err := LoadFeishuLogin(r)
	if err != nil {
		return web.Fail(err)
	}
	oplog.SetChanges(r, feishuLoginChanges(before), feishuLoginChanges(after))
	inertia.Flash(r, "status", "Feishu login saved.")
	return web.RedirectRoute("login-security.edit")
}

// FeishuCallbacks are the redirect URLs to enter in the Feishu app, by region.
func FeishuCallbacks(ctx context.Context) map[string]string {
	out := make(map[string]string, len(feishu.Regions))
	for _, region := range feishu.Regions {
		out[region] = urls.To(ctx, "/auth/"+region+"/callback")
	}
	return out
}

func feishuLoginChanges(login FeishuLogin) map[string]any {
	return map[string]any{
		KeyFeishuLoginRegion:      login.Region,
		KeyFeishuLoginAppID:       login.AppID,
		KeyFeishuLoginTenantKeys:  strings.Join(login.TenantKeys, ","),
		"feishu_login_has_secret": login.HasSecret,
	}
}
