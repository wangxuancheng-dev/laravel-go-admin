package dictionaries

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/softdelete"
	"app/internal/tenancy"
)

const cacheTTL = time.Hour

func ItemsByCode(ctx context.Context, code string) ([]DictionaryItem, error) {
	key := tenancy.Key(ctx, "dict:"+code)
	if cached, ok, err := tenancy.Cache(ctx).Get[[]DictionaryItem](ctx, key); err == nil && ok {
		return cached, nil
	}

	dict, err := model.Query[Dictionary]().Scope(softdelete.Alive[Dictionary]).Where("code", "=", code).First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return []DictionaryItem{}, nil
		}
		return nil, err
	}
	items, err := model.Query[DictionaryItem]().
		Scope(softdelete.Alive[DictionaryItem]).
		Where("dictionary_id", "=", dict.ID).
		Where("enabled", "=", true).
		OrderBy("sort").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	_ = tenancy.Cache(ctx).Put(ctx, key, items, cacheTTL)
	return items, nil
}

func ForgetCache(ctx context.Context, code string) {
	_ = tenancy.Cache(ctx).Forget(ctx, tenancy.Key(ctx, "dict:"+code))
}
