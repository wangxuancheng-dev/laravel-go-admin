package appbuilds

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/tenancy"
)

// Work is a build as the build computer receives it. The signing key is null
// for an app's first build, which makes one and sends it to APISigningKeyStore.
type Work struct {
	ID             int64           `json:"id"`
	Target         string          `json:"target"`
	App            json.RawMessage `json:"app"`
	GoogleServices *string         `json:"google_services"`
	SigningKey     *signingKey     `json:"signing_key"`
}

type signingKey struct {
	Keystore string `json:"keystore"`
	Password string `json:"password"`
}

// APIClaim hands the oldest queued build to the build computer asking; 204 when there is none.
func APIClaim(r *web.Request) *web.Response {
	if err := tenancy.Cache(r).Put(r, tenancy.Key(r, agentSeenKey), true, agentSeenFor); err != nil {
		return web.Fail(err)
	}
	build, err := claim(r)
	if err != nil {
		return web.Fail(err)
	}
	if build == nil {
		return web.NoContent()
	}
	app, err := model.Find[App](r, build.MemberAppID)
	if err != nil {
		return web.Fail(err)
	}
	work := Work{ID: build.ID, Target: build.Target, App: json.RawMessage(build.Config), GoogleServices: app.GoogleServices}
	if app.Keystore != nil && app.KeystorePassword != nil {
		work.SigningKey = &signingKey{Keystore: app.Keystore.Value, Password: app.KeystorePassword.Value}
	}
	return web.JSON(work)
}

// SigningKeyForm is named so the operation log redacts it (oplog.DefaultRedactKeys).
type SigningKeyForm struct {
	Keystore string `json:"keystore_secret"`
	Password string `json:"password"`
}

func (f *SigningKeyForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Keystore, rule.Required, rule.Max(20_000), rule.Func(base64Encoded)),
		rule.Field(&f.Password, rule.Required, rule.Min(16), rule.Max(200)),
	)
}

func base64Encoded(_ context.Context, field validation.Field) error {
	if _, err := base64.StdEncoding.DecodeString(field.String()); err != nil {
		return field.Fail("The :attribute must be base64.")
	}
	return nil
}

func APISigningKeyStore(r *web.Request) *web.Response {
	form, err := r.Validate[SigningKeyForm]()
	if err != nil {
		return web.Fail(err)
	}
	build, err := running(r)
	if err != nil {
		return web.Fail(err)
	}
	saved, err := keepSigningKey(r, build.MemberAppID, form.Keystore, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if !saved {
		return web.Abort(http.StatusConflict)
	}
	return web.NoContent()
}

type PackageForm struct {
	Package *web.Upload `json:"package"`
}

func (f *PackageForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Package, rule.Required))
}

func APIPackageStore(r *web.Request) *web.Response {
	form, err := r.Validate[PackageForm]()
	if err != nil {
		return web.Fail(err)
	}
	build, err := running(r)
	if err != nil {
		return web.Fail(err)
	}
	file, err := form.Package.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer file.Close()
	// Android packages are zip files.
	magic := make([]byte, 4)
	if _, err := io.ReadFull(file, magic); err != nil || string(magic) != "PK\x03\x04" {
		return i18n.Invalid(r, "package", "The file is not an Android package.")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return web.Fail(err)
	}
	return ended(keepPackage(r, build, file, form.Package.Size))
}

type FailureForm struct {
	Error string `json:"error"`
}

func (f *FailureForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Error, rule.Required, rule.Max(10_000)))
}

func APIFailureStore(r *web.Request) *web.Response {
	form, err := r.Validate[FailureForm]()
	if err != nil {
		return web.Fail(err)
	}
	build, err := running(r)
	if err != nil {
		return web.Fail(err)
	}
	return ended(finish(r, build, db.Values{"status": StatusFailed, "error": form.Error}))
}

// running is the route's build; one that ended, or timed out, is a 404.
func running(r *web.Request) (Build, error) {
	return model.Query[Build]().Where("status", "=", StatusRunning).FromRoute(r, "build")
}

func ended(done bool, err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}
	if !done {
		return web.Abort(http.StatusConflict)
	}
	return web.NoContent()
}
