package appbuilds

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/events"
	"app/internal/i18n"
	"app/internal/tenancy"
	"app/models"
	"app/modules/settings"
)

// Targets are the shell project's Android builds. iOS needs a Mac.
const (
	TargetChina  = "china"
	TargetGoogle = "google"
)

const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
)

const (
	// buildTimeout is how long a build may run before its computer counts as gone.
	buildTimeout = time.Hour
	// keptPackages is how many of an app's newest packages stay downloadable.
	keptPackages = 10
	agentSeenKey = "app-builds:agent"
	agentSeenFor = 5 * time.Minute
)

// App is a tenant's member app, or the site's own with tenancy off (no TenantID). Its signing key is made by the first build
// and never replaced: stores refuse an update signed with another one.
type App struct {
	ID               int64                    `json:"id"`
	TenantID         *int64                   `json:"tenant_id"`
	Name             string                   `json:"name"`
	AppID            string                   `json:"app_id"`
	Version          string                   `json:"version"`
	JPushAppKey      string                   `json:"jpush_app_key" db:"jpush_app_key"`
	GoogleServices   *string                  `json:"google_services"`
	LastBuild        int64                    `json:"last_build"`
	Keystore         *crypt.Encrypted[string] `json:"-"`
	KeystorePassword *crypt.Encrypted[string] `json:"-"`
	CreatedAt        time.Time                `json:"created_at"`
	UpdatedAt        time.Time                `json:"updated_at"`
}

func (App) TableName() string { return "member_apps" }

type Build struct {
	ID          int64      `json:"id"`
	MemberAppID int64      `json:"member_app_id"`
	UserID      *int64     `json:"user_id"`
	Target      string     `json:"target"`
	Version     string     `json:"version"`
	Build       int64      `json:"build"`
	Config      string     `json:"-"`
	Status      string     `json:"status"`
	Error       *string    `json:"error"`
	Path        *string    `json:"-"`
	Size        int64      `json:"size"`
	StartedAt   *time.Time `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (Build) TableName() string { return "app_builds" }

// extension is what the target's stores take.
func (b Build) extension() string {
	if b.Target == TargetGoogle {
		return "aab"
	}
	return "apk"
}

// shellConfig is the shell project's app.json.
type shellConfig struct {
	Name        string `json:"name"`
	SiteURL     string `json:"siteUrl"`
	PrivacyURL  string `json:"privacyUrl"`
	AppID       string `json:"appId"`
	Version     string `json:"version"`
	Build       int64  `json:"build"`
	JPushAppKey string `json:"jpushAppKey"`
}

// site is what a build takes from the tenant itself.
type site struct {
	URL        string `json:"url"`
	PrivacyURL string `json:"privacy_url"`
}

// siteOf reads the address and privacy policy of the tenant's site, or of the
// only one when tenant is nil, and says what is missing for a build.
func siteOf(ctx context.Context, tenant *models.Tenant) (site, error) {
	if tenant != nil {
		if !tenant.IsServing() {
			return site{}, i18n.NewError("The tenant is not running.")
		}
		inTenant, err := tenancy.Enter(ctx, *tenant)
		if err != nil {
			slog.ErrorContext(ctx, "The tenant's database did not open for an app build.", "tenant", tenant.Code, "error", err)
			return site{}, i18n.NewError("Could not open the tenant database.")
		}
		ctx = inTenant
	}
	values, err := settings.Map(ctx)
	if err != nil {
		return site{}, err
	}
	s := site{URL: strings.TrimSuffix(tenancy.CanonicalURL(ctx, "/"), "/"), PrivacyURL: values[settings.KeyPrivacyURL]}
	switch {
	case !strings.HasPrefix(s.URL, "https://"):
		return s, i18n.NewError("The site needs HTTPS.")
	case !strings.HasPrefix(s.PrivacyURL, "https://"):
		return s, i18n.NewError("Set a privacy policy link that starts with https:// in the site's Settings.")
	case values[settings.KeyLogoMediaID] == "":
		return s, i18n.NewError("Upload a logo in the site's Settings: the app's icon is made from it.")
	}
	return s, nil
}

// ownedBy limits apps to the tenant's, or the site's own when tenant is nil.
func ownedBy(tenant *models.Tenant) func(*model.Builder[App]) *model.Builder[App] {
	return func(q *model.Builder[App]) *model.Builder[App] {
		if tenant == nil {
			return q.WhereNull("tenant_id")
		}
		return q.Where("tenant_id", "=", tenant.ID)
	}
}

// appOf is the tenant's app, or nil before it is first saved.
func appOf(ctx context.Context, tenant *models.Tenant) (*App, error) {
	app, err := model.Query[App]().Scope(ownedBy(tenant)).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	return &app, err
}

// request queues a build with the next build number.
func request(ctx context.Context, tenant *models.Tenant, target string, userID int64) (Build, error) {
	var build Build
	if err := expire(ctx); err != nil {
		return build, err
	}
	s, err := siteOf(ctx, tenant)
	if err != nil {
		return build, err
	}
	err = db.Transaction(ctx, func(tx context.Context) error {
		// The increment locks the row, so two requests can't share a number.
		if _, err := model.Query[App]().Scope(ownedBy(tenant)).Increment(tx, "last_build", 1); err != nil {
			return err
		}
		app, err := appOf(tx, tenant)
		if err != nil {
			return err
		}
		if app == nil {
			return i18n.NewError("Save the app first.")
		}
		waiting, err := model.Query[Build]().Where("member_app_id", "=", app.ID).Where("target", "=", target).
			WhereIn("status", []string{StatusQueued, StatusRunning}).Exists(tx)
		if err != nil {
			return err
		}
		if waiting {
			return i18n.NewError("This app is already being built.")
		}
		config, err := json.Marshal(shellConfig{
			Name: app.Name, SiteURL: s.URL, PrivacyURL: s.PrivacyURL, AppID: app.AppID,
			Version: app.Version, Build: app.LastBuild, JPushAppKey: app.JPushAppKey,
		})
		if err != nil {
			return err
		}
		build = Build{
			MemberAppID: app.ID, UserID: &userID, Target: target, Version: app.Version, Build: app.LastBuild,
			Config: string(config), Status: StatusQueued,
		}
		return model.Create(tx, &build)
	})
	return build, err
}

// claim gives the oldest queued build to the computer asking, or nil. An app
// has one build running at a time: two first builds at once would each make a
// signing key.
func claim(ctx context.Context) (*Build, error) {
	if err := expire(ctx); err != nil {
		return nil, err
	}
	for {
		busy, err := model.Query[Build]().Where("status", "=", StatusRunning).Pluck[int64](ctx, "member_app_id")
		if err != nil {
			return nil, err
		}
		build, err := model.Query[Build]().Where("status", "=", StatusQueued).WhereNotIn("member_app_id", busy).OrderBy("id").First(ctx)
		if db.IsNotFound(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		started, err := start(ctx, &build)
		if err != nil {
			return nil, err
		}
		if started {
			return &build, nil
		}
	}
}

// start moves a queued build to running; false when another computer took it or
// another build of the same app first.
func start(ctx context.Context, build *Build) (bool, error) {
	now := date.Now(ctx).UTC()
	started := false
	err := db.Transaction(ctx, func(tx context.Context) error {
		// The update locks the app's row, so its builds start one after another.
		if _, err := model.Query[App]().Where("id", "=", build.MemberAppID).Update(tx, db.Values{"updated_at": now}); err != nil {
			return err
		}
		busy, err := model.Query[Build]().Where("member_app_id", "=", build.MemberAppID).Where("status", "=", StatusRunning).Exists(tx)
		if err != nil || busy {
			return err
		}
		moved, err := model.Query[Build]().Where("id", "=", build.ID).Where("status", "=", StatusQueued).
			Update(tx, db.Values{"status": StatusRunning, "started_at": now})
		started = moved == 1
		return err
	})
	if err != nil || !started {
		return false, err
	}
	build.Status, build.StartedAt = StatusRunning, &now
	return true, nil
}

// expire fails builds whose computer stopped answering; they have no error of their own.
func expire(ctx context.Context) error {
	now := date.Now(ctx).UTC()
	_, err := model.Query[Build]().Where("status", "=", StatusRunning).Where("started_at", "<", now.Add(-buildTimeout)).
		Update(ctx, db.Values{"status": StatusFailed, "finished_at": now})
	return err
}

// finish moves a running build to its end; false when it already ended.
func finish(ctx context.Context, build Build, values db.Values) (bool, error) {
	values["finished_at"] = date.Now(ctx).UTC()
	moved, err := model.Query[Build]().Where("id", "=", build.ID).Where("status", "=", StatusRunning).Update(ctx, values)
	return moved == 1, err
}

// keepPackage stores what the build computer sent; false when the build had
// already ended.
func keepPackage(ctx context.Context, build Build, in io.Reader, size int64) (bool, error) {
	disk := tenancy.SharedPrivateDisk()
	app, err := model.Find[App](ctx, build.MemberAppID)
	if err != nil {
		return false, err
	}
	var tenantID int64
	if app.TenantID != nil {
		tenantID = *app.TenantID
	}
	path := fmt.Sprintf("%s/%d.%s", packageDir(tenantID), build.ID, build.extension())
	// tenancy:shared
	if err := disk.WriteStream(ctx, path, in); err != nil {
		return false, err
	}
	done, err := finish(ctx, build, db.Values{"status": StatusSucceeded, "path": path, "size": size})
	if err != nil {
		return false, err
	}
	if !done {
		// The build timed out or its tenant was deleted meanwhile; a package sent twice stays.
		kept, err := model.Query[Build]().Where("id", "=", build.ID).Where("path", "=", path).Exists(ctx)
		if err != nil || kept {
			return false, err
		}
		// tenancy:shared
		return false, disk.Delete(ctx, path)
	}
	if err := prune(ctx, build.MemberAppID); err != nil {
		slog.WarnContext(ctx, "Old app packages were not deleted.", "error", err)
	}
	return true, nil
}

// packageDir is 0 for the only site of an install with tenancy off.
func packageDir(tenantID int64) string {
	return fmt.Sprintf("app-builds/%d", tenantID)
}

// deletePackages removes a deleted tenant's packages; its rows went with the tenant.
func deletePackages(ctx context.Context, e events.TenantDeleted) error {
	// tenancy:shared
	return tenancy.SharedPrivateDisk().DeleteDirectory(ctx, packageDir(e.TenantID))
}

func prune(ctx context.Context, appID int64) error {
	kept, err := model.Query[Build]().Where("member_app_id", "=", appID).WhereNotNull("path").OrderByDesc("id").Get(ctx)
	if err != nil || len(kept) <= keptPackages {
		return err
	}
	for _, old := range kept[keptPackages:] {
		// tenancy:shared
		if err := tenancy.SharedPrivateDisk().Delete(ctx, *old.Path); err != nil {
			return err
		}
		if err := model.Update(ctx, &old, db.Values{"path": nil}); err != nil {
			return err
		}
	}
	return nil
}

// keepSigningKey saves the key the first build made; false when the app has one.
func keepSigningKey(ctx context.Context, appID int64, keystore, password string) (bool, error) {
	saved, err := model.Query[App]().Where("id", "=", appID).WhereNull("keystore").Update(ctx, db.Values{
		"keystore": crypt.NewEncrypted(keystore), "keystore_password": crypt.NewEncrypted(password),
	})
	return saved == 1, err
}
