package settings

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

func Get(ctx context.Context, key, fallback string) (string, error) {
	row, err := model.Query[Setting]().Where("key", "=", key).First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return fallback, nil
		}
		return "", err
	}
	return row.Value, nil
}

func Map(ctx context.Context) (map[string]string, error) {
	rows, err := model.Query[Setting]().Get(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]string{
		KeySiteName:     "",
		KeySupportEmail: "",
		KeyDefaultTz:    "UTC",
		KeyLogoMediaID:  "",
	}
	for _, row := range rows {
		out[row.Key] = row.Value
	}
	return out, nil
}

func Put(ctx context.Context, key, value string) error {
	row, err := model.Query[Setting]().Where("key", "=", key).First(ctx)
	if err != nil {
		if !db.IsNotFound(err) {
			return err
		}
		return model.Create(ctx, &Setting{Key: key, Value: value})
	}
	return model.Update(ctx, &row, db.Values{"value": value})
}

func PutMany(ctx context.Context, values map[string]string) error {
	for key, value := range values {
		if err := Put(ctx, key, value); err != nil {
			return err
		}
	}
	return nil
}
