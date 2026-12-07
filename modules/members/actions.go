package members

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/quota"
)

var errLimit = errors.New("the plan's Members limit is reached")

func create(ctx context.Context, form *Form) (Member, error) {
	used, err := count(ctx)
	if err != nil {
		return Member{}, err
	}
	if quota.Reached(ctx, Limit, used) {
		return Member{}, errLimit
	}
	row := Member{
		Name: form.Name, Phone: form.Phone, Email: form.Email,
		Note: form.Note, Status: form.Status,
	}
	return row, model.Create(ctx, &row)
}

func count(ctx context.Context) (int64, error) {
	n, err := model.Query[Member]().Count(ctx)
	return int64(n), err
}

func update(ctx context.Context, row *Member, form *Form) error {
	return model.Update(ctx, row, db.Values{
		"name": form.Name, "phone": form.Phone, "email": form.Email,
		"note": form.Note, "status": form.Status,
	})
}

func destroy(ctx context.Context, row *Member) error {
	return model.Delete(ctx, row)
}
