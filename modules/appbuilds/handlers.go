package appbuilds

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
	"app/seclog"
)

type Form struct {
	Name           string `json:"name"`
	AppID          string `json:"app_id"`
	Version        string `json:"version"`
	JPushAppKey    string `json:"jpush_app_key"`
	GoogleServices string `json:"google_services"`
}

// Rules are the shell project's own (scripts/config.mjs), so a build isn't
// refused only once it runs.
func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(30), rule.NotRegex(`[\r\n]|//`)),
		rule.Field(&f.AppID, rule.Required, rule.Max(150), rule.Regex(`^[A-Za-z][A-Za-z0-9]*(\.[A-Za-z][A-Za-z0-9]*)+$`)),
		rule.Field(&f.Version, rule.Required, rule.Regex(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)),
		rule.Field(&f.JPushAppKey, rule.Regex(`^[0-9A-Fa-f]{24}$`)),
		rule.Field(&f.GoogleServices, rule.Max(20_000), rule.Func(f.forThisApp)),
	)
}

func (f *Form) forThisApp(_ context.Context, field validation.Field) error {
	if field.String() == "" {
		return nil
	}
	var file struct {
		Client []struct {
			Info struct {
				Android struct {
					Package string `json:"package_name"`
				} `json:"android_client_info"`
			} `json:"client_info"`
		} `json:"client"`
	}
	if err := json.Unmarshal([]byte(field.String()), &file); err == nil {
		for _, client := range file.Client {
			if client.Info.Android.Package == f.AppID {
				return nil
			}
		}
	}
	return field.Fail("Paste the google-services.json Firebase gave you for this package name.")
}

// tenantOf is the route's tenant; nil with tenancy off, where the site is the only one.
func tenantOf(r *web.Request) (*models.Tenant, error) {
	if singleSite(r) {
		return nil, nil
	}
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	return &tenant, err
}

func backToApp(r *web.Request, tenant *models.Tenant) *web.Response {
	if tenant == nil {
		return web.Redirect(tenancy.Path(r, "/app"))
	}
	return web.RedirectRoute("platform.tenants.app.show", "tenant", tenant.ID)
}

func Show(r *web.Request) *web.Response {
	tenant, err := tenantOf(r)
	if err != nil {
		return web.Fail(err)
	}
	app, err := appOf(r, tenant)
	if err != nil {
		return web.Fail(err)
	}
	if err := expire(r); err != nil {
		return web.Fail(err)
	}
	builds := []buildRow{}
	if app != nil {
		rows, err := model.Query[Build]().Where("member_app_id", "=", app.ID).OrderByDesc("id").Limit(20).Get(r)
		if err != nil {
			return web.Fail(err)
		}
		for _, b := range rows {
			builds = append(builds, buildRow{Build: b, Downloadable: b.Path != nil})
		}
	}
	problem := ""
	s, err := siteOf(r, tenant)
	if err != nil {
		missing, ok := errors.AsType[*i18n.Error](err)
		if !ok {
			return web.Fail(err)
		}
		problem = missing.Text.In(r)
	}
	online, err := tenancy.Cache(r).Has(r, tenancy.Key(r, agentSeenKey))
	if err != nil {
		return web.Fail(err)
	}
	var owner any // a nil map would reach the page as {}
	if tenant != nil {
		owner = map[string]any{"id": tenant.ID, "name": tenant.Name}
	}
	return inertia.Render("platform/tenants/App", inertia.Props{
		"tenant":          owner,
		"app":             app,
		"has_signing_key": app != nil && app.Keystore != nil,
		"site":            s,
		"problem":         problem,
		"builds":          builds,
		"agent_online":    online,
	})
}

type buildRow struct {
	Build
	Downloadable bool `json:"downloadable"`
}

func Update(r *web.Request) *web.Response {
	tenant, err := tenantOf(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	app, err := appOf(r, tenant)
	if err != nil {
		return web.Fail(err)
	}
	var services *string
	if form.GoogleServices != "" {
		services = &form.GoogleServices
	}
	if app == nil {
		var tenantID *int64
		if tenant != nil {
			tenantID = &tenant.ID
		}
		err = model.Create(r, &App{
			TenantID: tenantID, Name: form.Name, AppID: form.AppID, Version: form.Version,
			JPushAppKey: form.JPushAppKey, GoogleServices: services,
		})
	} else {
		err = model.Update(r, app, db.Values{
			"name": form.Name, "app_id": form.AppID, "version": form.Version,
			"jpush_app_key": form.JPushAppKey, "google_services": services,
		})
	}
	if db.IsUniqueViolation(err) {
		return i18n.Invalid(r, "app_id", "Another tenant's app has this package name.")
	}
	if err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "App saved.")
	return backToApp(r, tenant)
}

type buildForm struct {
	Target string `json:"target"`
}

func (f *buildForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Target, rule.Required, rule.In(TargetChina, TargetGoogle)))
}

func BuildStore(r *web.Request) *web.Response {
	tenant, err := tenantOf(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[buildForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := request(r, tenant, form.Target, authz.User(r).ID); err != nil {
		if refused, ok := errors.AsType[*i18n.Error](err); ok {
			return i18n.InvalidText(r, "target", refused.Text)
		}
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Build queued.")
	return backToApp(r, tenant)
}

func PackageShow(r *web.Request) *web.Response {
	build, err := model.FromRoute[Build](r, "build")
	if err != nil {
		return web.Fail(err)
	}
	if build.Path == nil {
		return web.Abort(404)
	}
	app, err := model.Find[App](r, build.MemberAppID)
	if err != nil {
		return web.Fail(err)
	}
	name := fmt.Sprintf("%s-%s-%d-%s.%s", app.AppID, build.Version, build.Build, build.Target, build.extension())
	return web.DiskDownload(tenancy.SharedPrivateDisk(), *build.Path, name)
}

// SigningKeyShow downloads the key and its password for a backup elsewhere:
// without them the app can never be updated in a store.
func SigningKeyShow(r *web.Request) *web.Response {
	tenant, err := tenantOf(r)
	if err != nil {
		return web.Fail(err)
	}
	app, err := appOf(r, tenant)
	if err != nil {
		return web.Fail(err)
	}
	if app == nil || app.Keystore == nil || app.KeystorePassword == nil {
		return web.Abort(404)
	}
	key, err := base64.StdEncoding.DecodeString(app.Keystore.Value)
	if err != nil {
		return web.Fail(err)
	}
	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	for name, content := range map[string][]byte{
		"release.jks":  key,
		"password.txt": []byte("alias: app\npassword: " + app.KeystorePassword.Value + "\n"),
	} {
		file, err := archive.Create(name)
		if err != nil {
			return web.Fail(err)
		}
		if _, err := file.Write(content); err != nil {
			return web.Fail(err)
		}
	}
	if err := archive.Close(); err != nil {
		return web.Fail(err)
	}
	user := authz.User(r)
	details := map[string]any{"app": app.AppID}
	if tenant != nil {
		details["tenant"] = tenant.Code
	}
	seclog.FromRequest(r, models.SecSigningKeyDownloaded, &user.ID, user.Email, details)
	return web.Attachment(app.AppID+"-signing-key.zip", io.Reader(&out))
}
