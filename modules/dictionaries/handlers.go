package dictionaries

import (
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/queryutil"
	"app/internal/softdelete"
	"app/internal/tenancy"
)

type DictForm struct {
	Code        string `json:"code" transform:"lowercase"`
	Name        string `json:"name"`
	Description string `json:"description"`
	dictID      int64
}

func (f *DictForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code, rule.Required, rule.Max(64), softdelete.Unique[Dictionary]().Ignore(f.dictID)),
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Description, rule.Max(255)),
	)
}

type ItemForm struct {
	Label        string `json:"label"`
	Value        string `json:"value"`
	Sort         int64  `json:"sort"`
	Enabled      bool   `json:"enabled"`
	itemID       int64
	dictionaryID int64
}

func (f *ItemForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Label, rule.Required, rule.Max(100)),
		rule.Field(&f.Value, rule.Required, rule.Max(100),
			softdelete.Unique[DictionaryItem]().Where("dictionary_id", f.dictionaryID).Ignore(f.itemID)),
	)
}

type IndexQuery struct {
	Trash bool   `json:"trash"`
	Q     string `json:"q"`
	Sort  string `json:"sort"`
	Dir   string `json:"dir"`
}

func (q *IndexQuery) Rules() validation.Rules {
	return validation.For(q, rule.Field(&q.Q, rule.Max(100)))
}

func Index(r *web.Request) *web.Response {
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	scope := softdelete.Alive[Dictionary]
	if q.Trash {
		scope = softdelete.OnlyTrashed[Dictionary]
	}
	query := model.Query[Dictionary]().Scope(scope)
	if term := strings.TrimSpace(q.Q); term != "" {
		pattern := "%" + queryutil.EscapeLike(term) + "%"
		query = query.WhereGroup(func(g *model.Builder[Dictionary]) *model.Builder[Dictionary] {
			return g.WhereLike("code", pattern, false).OrWhereLike("name", pattern, false)
		})
	}
	sort := queryutil.SortBy(q.Sort, q.Dir, queryutil.Sort{Column: "code", Dir: "asc"}, "code", "name", "created_at")
	rows, err := queryutil.ApplySort(query, sort).Paginate(r, queryutil.Page(r, 20))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/dictionaries/Index", inertia.Props{
		"dictionaries": rows.WithQueryString(),
		"trash":        q.Trash,
		"q":            strings.TrimSpace(q.Q),
		"sort":         sort.Column,
		"dir":          sort.Dir,
	})
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("admin/dictionaries/Form", inertia.Props{"dictionary": nil})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[DictForm]()
	if err != nil {
		return web.Fail(err)
	}
	dict, err := createDictionary(r, form)
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(dictionaryPath(r, dict, false))
}

func Show(r *web.Request) *web.Response {
	dict, err := aliveDictionary(r)
	if err != nil {
		return web.Fail(err)
	}
	q, err := r.Query[IndexQuery]()
	if err != nil {
		return web.Fail(err)
	}
	scope := softdelete.Alive[DictionaryItem]
	if q.Trash {
		scope = softdelete.OnlyTrashed[DictionaryItem]
	}
	items, err := model.Query[DictionaryItem]().
		Scope(scope).
		Where("dictionary_id", "=", dict.ID).
		OrderBy("sort").
		OrderBy("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/dictionaries/Show", inertia.Props{
		"dictionary": dict,
		"items":      items,
		"trash":      q.Trash,
	})
}

func Edit(r *web.Request) *web.Response {
	dict, err := aliveDictionary(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/dictionaries/Form", inertia.Props{"dictionary": dict})
}

func Update(r *web.Request) *web.Response {
	dict, err := aliveDictionary(r)
	if err != nil {
		return web.Fail(err)
	}
	form := DictForm{dictID: dict.ID}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	if err := updateDictionary(r, &dict, form); err != nil {
		return web.Fail(err)
	}
	return web.Redirect(dictionaryPath(r, dict, false))
}

func Destroy(r *web.Request) *web.Response {
	dict, err := aliveDictionary(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := trashDictionary(r, &dict); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Dictionary moved to trash.")
	return web.Redirect(tenancy.Path(r, "/dictionaries"))
}

// Restore brings back a soft-deleted dictionary and its trashed items.
func Restore(r *web.Request) *web.Response {
	dict, err := trashedDictionary(r)
	if err != nil {
		return web.Fail(err)
	}
	err = restoreDictionary(r, &dict)
	if db.IsUniqueViolation(err) {
		i18n.Flash(r, "error", "Can't restore: that code is already in use.")
		return web.Redirect(tenancy.Path(r, "/dictionaries?trash=1"))
	}
	if err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Dictionary restored.")
	return web.Redirect(tenancy.Path(r, "/dictionaries?trash=1"))
}

// ForceDestroy permanently removes a soft-deleted dictionary.
func ForceDestroy(r *web.Request) *web.Response {
	dict, err := trashedDictionary(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := forceDeleteDictionary(r, &dict); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Dictionary permanently deleted.")
	return web.Redirect(tenancy.Path(r, "/dictionaries?trash=1"))
}

func StoreItem(r *web.Request) *web.Response {
	dict, err := aliveDictionary(r)
	if err != nil {
		return web.Fail(err)
	}
	form := ItemForm{dictionaryID: dict.ID}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	if err := createItem(r, dict, form); err != nil {
		return web.Fail(err)
	}
	return web.Redirect(dictionaryPath(r, dict, false))
}

func UpdateItem(r *web.Request) *web.Response {
	dict, item, err := itemOf(r, aliveItem)
	if err != nil {
		return web.Fail(err)
	}
	form := ItemForm{itemID: item.ID, dictionaryID: dict.ID}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	if err := updateItem(r, dict, &item, form); err != nil {
		return web.Fail(err)
	}
	return web.Redirect(dictionaryPath(r, dict, false))
}

func DestroyItem(r *web.Request) *web.Response {
	dict, item, err := itemOf(r, aliveItem)
	if err != nil {
		return web.Fail(err)
	}
	if err := trashItem(r, dict, &item); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Item moved to trash.")
	return web.Redirect(dictionaryPath(r, dict, false))
}

// RestoreItem brings back a soft-deleted dictionary item.
func RestoreItem(r *web.Request) *web.Response {
	dict, item, err := itemOf(r, trashedItem)
	if err != nil {
		return web.Fail(err)
	}
	err = restoreItem(r, dict, &item)
	if db.IsUniqueViolation(err) {
		i18n.Flash(r, "error", "Can't restore: that value is already in use.")
		return web.Redirect(dictionaryPath(r, dict, true))
	}
	if err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Item restored.")
	return web.Redirect(dictionaryPath(r, dict, true))
}

// ForceDestroyItem permanently removes a soft-deleted dictionary item.
func ForceDestroyItem(r *web.Request) *web.Response {
	dict, item, err := itemOf(r, trashedItem)
	if err != nil {
		return web.Fail(err)
	}
	if err := forceDeleteItem(r, dict, &item); err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Item permanently deleted.")
	return web.Redirect(dictionaryPath(r, dict, true))
}

func APIByCode(r *web.Request) *web.Response {
	code := r.PathValue("code")
	items, err := ItemsByCode(r, code)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(items)
}

func aliveDictionary(r *web.Request) (Dictionary, error) {
	return model.Query[Dictionary]().Scope(softdelete.Alive[Dictionary]).FromRoute(r, "dictionary")
}

func trashedDictionary(r *web.Request) (Dictionary, error) {
	return model.Query[Dictionary]().Scope(softdelete.OnlyTrashed[Dictionary]).FromRoute(r, "dictionary")
}

func aliveItem(r *web.Request) (DictionaryItem, error) {
	return model.Query[DictionaryItem]().Scope(softdelete.Alive[DictionaryItem]).FromRoute(r, "item")
}

func trashedItem(r *web.Request) (DictionaryItem, error) {
	return model.Query[DictionaryItem]().Scope(softdelete.OnlyTrashed[DictionaryItem]).FromRoute(r, "item")
}

// itemOf loads the route's live dictionary and its item (found with find),
// answering 404 for an item of another dictionary.
func itemOf(r *web.Request, find func(*web.Request) (DictionaryItem, error)) (Dictionary, DictionaryItem, error) {
	dict, err := aliveDictionary(r)
	if err != nil {
		return dict, DictionaryItem{}, err
	}
	item, err := find(r)
	if err != nil {
		return dict, item, err
	}
	if item.DictionaryID != dict.ID {
		return dict, item, &db.NotFoundError{Table: "dictionary_items"}
	}
	return dict, item, nil
}

// dictionaryPath is the dictionary's page, or its trashed items.
func dictionaryPath(r *web.Request, dict Dictionary, trash bool) string {
	p := "/dictionaries/" + strconv.FormatInt(dict.ID, 10)
	if trash {
		p += "?trash=1"
	}
	return tenancy.Path(r, p)
}
