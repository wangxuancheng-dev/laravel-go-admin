package dictionaries

import (
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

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
	Trash bool `json:"trash"`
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
	rows, err := model.Query[Dictionary]().Scope(scope).OrderBy("code").Paginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/dictionaries/Index", inertia.Props{"dictionaries": rows, "trash": q.Trash})
}

func Create(r *web.Request) *web.Response {
	return inertia.Render("admin/dictionaries/Form", inertia.Props{"dictionary": nil})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[DictForm]()
	if err != nil {
		return web.Fail(err)
	}
	dict := Dictionary{Code: form.Code, Name: form.Name}
	if form.Description != "" {
		dict.Description = &form.Description
	}
	if err := model.Create(r, &dict); err != nil {
		return web.Fail(err)
	}
	return web.Redirect(tenancy.Path(r, "/dictionaries/"+strconv.FormatInt(dict.ID, 10)))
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
	values := db.Values{"code": form.Code, "name": form.Name, "description": nil}
	if form.Description != "" {
		values["description"] = form.Description
	}
	oldCode := dict.Code
	if err := model.Update(r, &dict, values); err != nil {
		return web.Fail(err)
	}
	ForgetCache(r, oldCode)
	ForgetCache(r, form.Code)
	return web.Redirect(tenancy.Path(r, "/dictionaries/"+strconv.FormatInt(dict.ID, 10)))
}

func Destroy(r *web.Request) *web.Response {
	dict, err := aliveDictionary(r)
	if err != nil {
		return web.Fail(err)
	}
	code := dict.Code
	items, err := model.Query[DictionaryItem]().
		Scope(softdelete.Alive[DictionaryItem]).
		Where("dictionary_id", "=", dict.ID).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for i := range items {
		if err := softdelete.Delete(r, &items[i]); err != nil {
			return web.Fail(err)
		}
	}
	if err := softdelete.Delete(r, &dict); err != nil {
		return web.Fail(err)
	}
	ForgetCache(r, code)
	r.Session().Flash("status", "Dictionary moved to trash.")
	return web.Redirect(tenancy.Path(r, "/dictionaries"))
}

// Restore brings back a soft-deleted dictionary and its trashed items.
func Restore(r *web.Request) *web.Response {
	dict, err := trashedDictionary(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := softdelete.Restore(r, &dict); err != nil {
		if db.IsUniqueViolation(err) {
			r.Session().Flash("status", "Can't restore: that code is already in use.")
			return web.Redirect(tenancy.Path(r, "/dictionaries?trash=1"))
		}
		return web.Fail(err)
	}
	items, err := model.Query[DictionaryItem]().
		Scope(softdelete.OnlyTrashed[DictionaryItem]).
		Where("dictionary_id", "=", dict.ID).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for i := range items {
		if err := softdelete.Restore(r, &items[i]); err != nil {
			return web.Fail(err)
		}
	}
	ForgetCache(r, dict.Code)
	r.Session().Flash("status", "Dictionary restored.")
	return web.Redirect(tenancy.Path(r, "/dictionaries?trash=1"))
}

// ForceDestroy permanently removes a soft-deleted dictionary.
func ForceDestroy(r *web.Request) *web.Response {
	dict, err := trashedDictionary(r)
	if err != nil {
		return web.Fail(err)
	}
	code := dict.Code
	if err := softdelete.ForceDelete(r, &dict); err != nil {
		return web.Fail(err)
	}
	ForgetCache(r, code)
	r.Session().Flash("status", "Dictionary permanently deleted.")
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
	item := DictionaryItem{
		DictionaryID: dict.ID,
		Label:        form.Label,
		Value:        form.Value,
		Sort:         form.Sort,
		Enabled:      form.Enabled,
	}
	if err := model.Create(r, &item); err != nil {
		return web.Fail(err)
	}
	ForgetCache(r, dict.Code)
	return web.Redirect(tenancy.Path(r, "/dictionaries/"+strconv.FormatInt(dict.ID, 10)))
}

func UpdateItem(r *web.Request) *web.Response {
	dict, err := aliveDictionary(r)
	if err != nil {
		return web.Fail(err)
	}
	item, err := aliveItem(r)
	if err != nil {
		return web.Fail(err)
	}
	if item.DictionaryID != dict.ID {
		return web.Abort(404)
	}
	form := ItemForm{itemID: item.ID, dictionaryID: dict.ID}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}
	if err := model.Update(r, &item, db.Values{
		"label": form.Label, "value": form.Value, "sort": form.Sort, "enabled": form.Enabled,
	}); err != nil {
		return web.Fail(err)
	}
	ForgetCache(r, dict.Code)
	return web.Redirect(tenancy.Path(r, "/dictionaries/"+strconv.FormatInt(dict.ID, 10)))
}

func DestroyItem(r *web.Request) *web.Response {
	dict, err := aliveDictionary(r)
	if err != nil {
		return web.Fail(err)
	}
	item, err := aliveItem(r)
	if err != nil {
		return web.Fail(err)
	}
	if item.DictionaryID != dict.ID {
		return web.Abort(404)
	}
	if err := softdelete.Delete(r, &item); err != nil {
		return web.Fail(err)
	}
	ForgetCache(r, dict.Code)
	r.Session().Flash("status", "Item moved to trash.")
	return web.Redirect(tenancy.Path(r, "/dictionaries/"+strconv.FormatInt(dict.ID, 10)))
}

// RestoreItem brings back a soft-deleted dictionary item.
func RestoreItem(r *web.Request) *web.Response {
	dict, err := aliveDictionary(r)
	if err != nil {
		return web.Fail(err)
	}
	item, err := trashedItem(r)
	if err != nil {
		return web.Fail(err)
	}
	if item.DictionaryID != dict.ID {
		return web.Abort(404)
	}
	if err := softdelete.Restore(r, &item); err != nil {
		if db.IsUniqueViolation(err) {
			r.Session().Flash("status", "Can't restore: that value is already in use.")
			return web.Redirect(tenancy.Path(r, "/dictionaries/"+strconv.FormatInt(dict.ID, 10)+"?trash=1"))
		}
		return web.Fail(err)
	}
	ForgetCache(r, dict.Code)
	r.Session().Flash("status", "Item restored.")
	return web.Redirect(tenancy.Path(r, "/dictionaries/"+strconv.FormatInt(dict.ID, 10)+"?trash=1"))
}

// ForceDestroyItem permanently removes a soft-deleted dictionary item.
func ForceDestroyItem(r *web.Request) *web.Response {
	dict, err := aliveDictionary(r)
	if err != nil {
		return web.Fail(err)
	}
	item, err := trashedItem(r)
	if err != nil {
		return web.Fail(err)
	}
	if item.DictionaryID != dict.ID {
		return web.Abort(404)
	}
	if err := softdelete.ForceDelete(r, &item); err != nil {
		return web.Fail(err)
	}
	ForgetCache(r, dict.Code)
	r.Session().Flash("status", "Item permanently deleted.")
	return web.Redirect(tenancy.Path(r, "/dictionaries/"+strconv.FormatInt(dict.ID, 10)+"?trash=1"))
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
