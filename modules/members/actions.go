package members

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/internal/quota"
)

func isMissing(err error) bool {
	var notFound *db.NotFoundError
	return errors.As(err, &notFound)
}

var errLimit = errors.New("the plan's Members limit is reached")

func create(ctx context.Context, form *Form) (Member, error) {
	row := Member{
		Name: form.Name, Phone: form.Phone, Email: form.Email,
		Note: form.Note, Status: form.Status,
	}
	if form.Password != "" {
		hashed, err := hash.Make(ctx, form.Password)
		if err != nil {
			return Member{}, err
		}
		row.Password = hashed
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if quota.Current(ctx)[Limit] > 0 {
			n, err := db.Table("tenant_identity").LockForUpdate().Count(ctx)
			if err != nil {
				return err
			}
			if n == 0 {
				return errors.New("tenant identity stamp is missing")
			}
			used, err := count(ctx)
			if err != nil {
				return err
			}
			if quota.Reached(ctx, Limit, used) {
				return errLimit
			}
		}
		return model.Create(ctx, &row)
	})
	return row, err
}

func count(ctx context.Context) (int64, error) {
	n, err := model.Query[Member]().Count(ctx)
	return int64(n), err
}

func update(ctx context.Context, row *Member, form *Form) error {
	values := db.Values{
		"name": form.Name, "phone": form.Phone, "email": form.Email,
		"note": form.Note, "status": form.Status,
	}
	if form.Password != "" {
		hashed, err := hash.Make(ctx, form.Password)
		if err != nil {
			return err
		}
		values["password"] = hashed
	}
	return model.Update(ctx, row, values)
}

func destroy(ctx context.Context, row *Member) error {
	return model.Delete(ctx, row)
}

func findForLogin(ctx context.Context, email string) (*Member, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return nil, nil
	}
	row, err := model.Query[Member]().
		Where("email", "=", email).
		Where("status", "=", StatusActive).
		First(ctx)
	if err != nil {
		if isMissing(err) {
			return nil, nil
		}
		return nil, err
	}
	if row.Password == "" {
		return nil, nil
	}
	return &row, nil
}

func updateAccount(ctx context.Context, row *Member, name, password string) error {
	values := db.Values{"name": name}
	if password != "" {
		hashed, err := hash.Make(ctx, password)
		if err != nil {
			return err
		}
		values["password"] = hashed
	}
	if err := model.Update(ctx, row, values); err != nil {
		return err
	}
	if hashed, ok := values["password"].(string); ok {
		row.Password = hashed
	}
	return nil
}

func emailUnique(ignoreID int64) model.UniqueRule[Member] {
	unique := model.Unique[Member]().Message("That email is already in use.")
	if ignoreID > 0 {
		return unique.Ignore(ignoreID)
	}
	return unique
}
