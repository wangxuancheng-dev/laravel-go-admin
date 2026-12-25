package articles

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/authz"
	"app/internal/i18n"
	"app/internal/softdelete"
	"app/internal/tenancy"
)

// Restore brings back a soft-deleted article.
func Restore(r *web.Request) *web.Response {
	article, err := trashedOwned(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := softdelete.Restore(r, &article); err != nil {
		if db.IsUniqueViolation(err) {
			i18n.Flash(r, "error", "Can't restore: that slug is already in use.")
			return web.Redirect(tenancy.Path(r, "/articles?trash=1"))
		}
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Article restored.")
	return web.Redirect(tenancy.Path(r, "/articles?trash=1"))
}

// ForceDestroy permanently removes a soft-deleted article.
func ForceDestroy(r *web.Request) *web.Response {
	article, err := trashedOwned(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := forceDelete(r, &article); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Article permanently deleted.")
	return web.Redirect(tenancy.Path(r, "/articles?trash=1"))
}

func trashedOwned(r *web.Request) (Article, error) {
	article, err := model.Query[Article]().Scope(softdelete.OnlyTrashed[Article]).
		Scope(authz.Visible[Article](r, "user_id")).FromRoute(r, "article")
	if err != nil {
		return article, err
	}
	if err := authz.Owns(r, article.UserID, ManageAll); err != nil {
		if errors.Is(err, auth.ErrUnauthenticated) {
			return article, err
		}
		return article, auth.Deny("You can only change your own articles.")
	}
	return article, nil
}
