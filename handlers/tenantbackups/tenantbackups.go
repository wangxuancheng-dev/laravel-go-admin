// Package tenantbackups lets platform operators download a tenant's backups.
package tenantbackups

import (
	"errors"
	"io"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions/tenants"
	"app/authz"
	"app/models"
	"app/seclog"
)

func Download(r *web.Request) *web.Response {
	tenant, err := model.FromRoute[models.Tenant](r, "tenant")
	if err != nil {
		return web.Fail(err)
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
	seclog.FromRequest(r, models.SecBackupDownloaded, &user.ID, user.Email, map[string]any{
		"backup": name,
		"tenant": tenant.Code,
	})
	return web.StreamDownload(filename, func(w io.Writer) error {
		defer in.Close()
		_, err := io.Copy(w, in)
		return err
	})
}
