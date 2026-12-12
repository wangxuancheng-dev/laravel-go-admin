package dictionaries

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/softdelete"
)

// Every write to a dictionary or its items goes through this file, which
// drops the cached item list ItemsByCode serves, so no entry point can leave
// API readers with stale items.

func createDictionary(ctx context.Context, form DictForm) (Dictionary, error) {
	dict := Dictionary{Code: form.Code, Name: form.Name}
	if form.Description != "" {
		dict.Description = &form.Description
	}
	if err := model.Create(ctx, &dict); err != nil {
		return dict, err
	}
	forgetCache(ctx, dict.Code)
	return dict, nil
}

func updateDictionary(ctx context.Context, dict *Dictionary, form DictForm) error {
	values := db.Values{"code": form.Code, "name": form.Name, "description": nil}
	if form.Description != "" {
		values["description"] = form.Description
	}
	oldCode := dict.Code
	if err := model.Update(ctx, dict, values); err != nil {
		return err
	}
	forgetCache(ctx, oldCode)
	forgetCache(ctx, dict.Code)
	return nil
}

// trashDictionary trashes a dictionary with its live items. They share one
// deleted_at, which is how restoreDictionary tells them from items that were
// trashed on their own earlier.
func trashDictionary(ctx context.Context, dict *Dictionary) error {
	now := date.Now(ctx).UTC()
	err := db.Transaction(ctx, func(tx context.Context) error {
		if _, err := model.Query[DictionaryItem]().
			Scope(softdelete.Alive[DictionaryItem]).
			Where("dictionary_id", "=", dict.ID).
			Update(tx, db.Values{"deleted_at": now}); err != nil {
			return err
		}
		return model.Update(tx, dict, db.Values{"deleted_at": now})
	})
	if err != nil {
		return err
	}
	forgetCache(ctx, dict.Code)
	return nil
}

// restoreDictionary brings back a dictionary and the items trashed with it.
func restoreDictionary(ctx context.Context, dict *Dictionary) error {
	deletedAt := *dict.DeletedAt
	err := db.Transaction(ctx, func(tx context.Context) error {
		if err := softdelete.Restore(tx, dict); err != nil {
			return err
		}
		_, err := model.Query[DictionaryItem]().
			Where("dictionary_id", "=", dict.ID).
			Where("deleted_at", "=", deletedAt).
			Update(tx, db.Values{"deleted_at": nil})
		return err
	})
	if err != nil {
		return err
	}
	forgetCache(ctx, dict.Code)
	return nil
}

func forceDeleteDictionary(ctx context.Context, dict *Dictionary) error {
	if err := softdelete.ForceDelete(ctx, dict); err != nil {
		return err
	}
	forgetCache(ctx, dict.Code)
	return nil
}

func createItem(ctx context.Context, dict Dictionary, form ItemForm) error {
	item := DictionaryItem{
		DictionaryID: dict.ID,
		Label:        form.Label,
		Value:        form.Value,
		Sort:         form.Sort,
		Enabled:      form.Enabled,
	}
	if err := model.Create(ctx, &item); err != nil {
		return err
	}
	forgetCache(ctx, dict.Code)
	return nil
}

func updateItem(ctx context.Context, dict Dictionary, item *DictionaryItem, form ItemForm) error {
	if err := model.Update(ctx, item, db.Values{
		"label": form.Label, "value": form.Value, "sort": form.Sort, "enabled": form.Enabled,
	}); err != nil {
		return err
	}
	forgetCache(ctx, dict.Code)
	return nil
}

func trashItem(ctx context.Context, dict Dictionary, item *DictionaryItem) error {
	if err := softdelete.Delete(ctx, item); err != nil {
		return err
	}
	forgetCache(ctx, dict.Code)
	return nil
}

func restoreItem(ctx context.Context, dict Dictionary, item *DictionaryItem) error {
	if err := softdelete.Restore(ctx, item); err != nil {
		return err
	}
	forgetCache(ctx, dict.Code)
	return nil
}

func forceDeleteItem(ctx context.Context, dict Dictionary, item *DictionaryItem) error {
	if err := softdelete.ForceDelete(ctx, item); err != nil {
		return err
	}
	forgetCache(ctx, dict.Code)
	return nil
}
