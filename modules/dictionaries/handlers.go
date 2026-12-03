package dictionaries

import (
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/tenancy"
)

type DictForm struct {
	Code        string `json:"code" transform:"lowercase"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (f *DictForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code, rule.Required, rule.Max(64)),
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.Description, rule.Max(255)),
	)
}

type ItemForm struct {
	Label   string `json:"label"`
	Value   string `json:"value"`
	Sort    int64  `json:"sort"`
	Enabled bool   `json:"enabled"`
}

func (f *ItemForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Label, rule.Required, rule.Max(100)),
		rule.Field(&f.Value, rule.Required, rule.Max(100)),
	)
}

func Index(r *web.Request) *web.Response {
	rows, err := model.Query[Dictionary]().OrderBy("code").Paginate(r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/dictionaries/Index", inertia.Props{"dictionaries": rows})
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
	dict, err := model.FromRoute[Dictionary](r, "dictionary")
	if err != nil {
		return web.Fail(err)
	}
	items, err := model.Query[DictionaryItem]().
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
	})
}

func Edit(r *web.Request) *web.Response {
	dict, err := model.FromRoute[Dictionary](r, "dictionary")
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("admin/dictionaries/Form", inertia.Props{"dictionary": dict})
}

func Update(r *web.Request) *web.Response {
	dict, err := model.FromRoute[Dictionary](r, "dictionary")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[DictForm]()
	if err != nil {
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
	dict, err := model.FromRoute[Dictionary](r, "dictionary")
	if err != nil {
		return web.Fail(err)
	}
	code := dict.Code
	if err := model.Delete(r, &dict); err != nil {
		return web.Fail(err)
	}
	ForgetCache(r, code)
	return web.Redirect(tenancy.Path(r, "/dictionaries"))
}

func StoreItem(r *web.Request) *web.Response {
	dict, err := model.FromRoute[Dictionary](r, "dictionary")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ItemForm]()
	if err != nil {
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
	dict, err := model.FromRoute[Dictionary](r, "dictionary")
	if err != nil {
		return web.Fail(err)
	}
	item, err := model.FromRoute[DictionaryItem](r, "item")
	if err != nil {
		return web.Fail(err)
	}
	if item.DictionaryID != dict.ID {
		return web.Abort(404)
	}
	form, err := r.Validate[ItemForm]()
	if err != nil {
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
	dict, err := model.FromRoute[Dictionary](r, "dictionary")
	if err != nil {
		return web.Fail(err)
	}
	item, err := model.FromRoute[DictionaryItem](r, "item")
	if err != nil {
		return web.Fail(err)
	}
	if item.DictionaryID != dict.ID {
		return web.Abort(404)
	}
	if err := model.Delete(r, &item); err != nil {
		return web.Fail(err)
	}
	ForgetCache(r, dict.Code)
	return web.Redirect(tenancy.Path(r, "/dictionaries/"+strconv.FormatInt(dict.ID, 10)))
}

func APIByCode(r *web.Request) *web.Response {
	code := r.PathValue("code")
	items, err := ItemsByCode(r, code)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(items)
}
