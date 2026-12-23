package articles

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
)

// listCategories is every category in order, with how many live articles it holds.
func listCategories(ctx context.Context) ([]ArticleCategory, error) {
	return model.Query[ArticleCategory]().
		WithCountWhere("articles", func(q *model.Builder[Article]) *model.Builder[Article] {
			return q.WhereNull("deleted_at")
		}).
		OrderBy("position").
		OrderBy("id").
		Get(ctx)
}

type CategoryForm struct {
	Name string `json:"name"`
	Slug string `json:"slug" transform:"lowercase"`
}

func (f *CategoryForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100), rule.Regex(`\S`)),
		rule.Field(&f.Slug, rule.Required, rule.Max(100), rule.Regex(`^[a-z0-9]+(-[a-z0-9]+)*$`)),
	)
}

var (
	errCategoryNameTaken = errors.New("articles: category name taken")
	errCategorySlugTaken = errors.New("articles: category slug taken")
)

// CategoryIndex lists categories as JSON, for API readers and the article pages.
func CategoryIndex(r *web.Request) *web.Response {
	categories, err := listCategories(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"data": categories})
}

func CategoryStore(r *web.Request) *web.Response {
	form, err := r.Validate[CategoryForm]()
	if err != nil {
		return web.Fail(err)
	}
	last, err := model.Query[ArticleCategory]().Max[*int](r, "position")
	if err != nil {
		return web.Fail(err)
	}
	category := ArticleCategory{Name: strings.TrimSpace(form.Name), Slug: form.Slug, Position: 1}
	if last != nil {
		category.Position = *last + 1
	}
	if failed := categoryFailure(r, saveCategory(r, &category, nil)); failed != nil {
		return failed
	}
	i18n.Flash(r, "status", "Category created.")
	return web.Back()
}

func CategoryUpdate(r *web.Request) *web.Response {
	category, err := model.Query[ArticleCategory]().FromRoute(r, "articleCategory")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[CategoryForm]()
	if err != nil {
		return web.Fail(err)
	}
	values := db.Values{"name": strings.TrimSpace(form.Name), "slug": form.Slug}
	if failed := categoryFailure(r, saveCategory(r, &category, values)); failed != nil {
		return failed
	}
	i18n.Flash(r, "status", "Category updated.")
	return web.Back()
}

// CategoryDestroy deletes a category; its articles stay, in no category.
func CategoryDestroy(r *web.Request) *web.Response {
	category, err := model.Query[ArticleCategory]().FromRoute(r, "articleCategory")
	if err != nil {
		return web.Fail(err)
	}
	err = db.Transaction(r, func(tx context.Context) error {
		if _, err := model.Query[Article]().Where("category_id", "=", category.ID).Update(tx, db.Values{"category_id": nil}); err != nil {
			return err
		}
		return model.Delete(tx, &category)
	})
	if err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Category deleted. Its articles are now uncategorized.")
	return web.Back()
}

type CategoryOrderForm struct {
	IDs []int64 `json:"ids"`
}

func (f *CategoryOrderForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.IDs, rule.Required, rule.Min(1), rule.Max(500)))
}

// CategoryOrderUpdate puts the categories in the order given; ones left out
// keep their place after them.
func CategoryOrderUpdate(r *web.Request) *web.Response {
	form, err := r.Validate[CategoryOrderForm]()
	if err != nil {
		return web.Fail(err)
	}
	err = db.Transaction(r, func(tx context.Context) error {
		for i, id := range form.IDs {
			if _, err := model.Query[ArticleCategory]().Where("id", "=", id).Update(tx, db.Values{"position": i + 1}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

// saveCategory creates category, or with values changes it, keeping names
// and slugs unique.
func saveCategory(ctx context.Context, category *ArticleCategory, values db.Values) error {
	name, slug := category.Name, category.Slug
	if values != nil {
		name, _ = values["name"].(string)
		slug, _ = values["slug"].(string)
	}
	others := func() *model.Builder[ArticleCategory] {
		return model.Query[ArticleCategory]().Where("id", "!=", category.ID)
	}
	if taken, err := others().Where("name", "=", name).Exists(ctx); err != nil || taken {
		return errors.Join(err, takenIf(taken, errCategoryNameTaken))
	}
	if taken, err := others().Where("slug", "=", slug).Exists(ctx); err != nil || taken {
		return errors.Join(err, takenIf(taken, errCategorySlugTaken))
	}
	if values == nil {
		return model.Create(ctx, category)
	}
	return model.Update(ctx, category, values)
}

func takenIf(taken bool, err error) error {
	if taken {
		return err
	}
	return nil
}

func categoryFailure(r *web.Request, err error) *web.Response {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errCategoryNameTaken):
		return i18n.Invalid(r, "name", "A category with this name already exists.")
	case errors.Is(err, errCategorySlugTaken):
		return i18n.Invalid(r, "slug", "A category with this slug already exists.")
	default:
		return web.Fail(err)
	}
}
