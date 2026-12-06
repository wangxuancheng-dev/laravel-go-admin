// Package backups lets a tenant's admins see and download the backups the
// platform keeps of their workspace.
package backups

import (
	"errors"
	"io"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/actions/tenants"
	"app/authz"
	"app/internal/quota"
	"app/internal/tenancy"
	"app/models"
	"app/seclog"
)

func Index(r *web.Request) *web.Response {
	tenant := tenancy.From(r).Tenant
	if tenant == nil {
		return web.Abort(404)
	}
	list, err := tenants.ListBackups(r, tenant.Code)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/backups/Index", inertia.Props{
		"backups": list,
		"keep":    quota.Current(r)[quota.BackupsKept],
	})
}

func Download(r *web.Request) *web.Response {
	tenant := tenancy.From(r).Tenant
	if tenant == nil {
		return web.Abort(404)
	}
	name := r.PathValue("backup")
	in, filename, err := tenants.ReadBackup(r, tenant.Code, name)
	if errors.Is(err, tenants.ErrNoBackup) {
		return web.Abort(404)
	}
	if err != nil {
		return web.Fail(err)
	}
	user := authz.User(r)
	seclog.FromRequest(r, models.SecBackupDownloaded, &user.ID, user.Email, map[string]any{"backup": name})
	return web.StreamDownload(filename, func(w io.Writer) error {
		defer in.Close()
		_, err := io.Copy(w, in)
		return err
	})
}
