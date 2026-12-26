package members

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/internal/quota"
	"app/modules/privacy"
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
		// Admin-created sign-in is trusted; self-register leaves this nil.
		now := date.Now(ctx)
		row.EmailVerifiedAt = &now
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := assertMemberQuota(ctx); err != nil {
			return err
		}
		return model.Create(ctx, &row)
	})
	return row, refuseTaken(err)
}

// refuseTaken turns the database's refusal of an email that another request
// saved since validation into the form error for it.
func refuseTaken(err error) error {
	if db.IsUniqueViolation(err) {
		return &web.InputError{Fields: validation.Errors{{Field: "email", Messages: []string{emailTaken}}}}
	}
	return err
}

func assertMemberQuota(ctx context.Context) error {
	if quota.Current(ctx)[Limit] <= 0 {
		return nil
	}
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
	return nil
}

func count(ctx context.Context) (int64, error) {
	n, err := model.Query[Member]().Count(ctx)
	return int64(n), err
}

func update(ctx context.Context, row *Member, form *Form) error {
	form.Phone = privacy.Keep(form.Phone, row.Phone, privacy.Phone)
	form.Email = privacy.Keep(form.Email, row.Email, privacy.Email)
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
	// Admin editing a member that can sign in marks the email verified.
	if form.Password != "" || (form.Email != "" && row.Password != "") {
		values["email_verified_at"] = date.Now(ctx)
	}
	if form.Phone != row.Phone {
		values["phone_verified_at"] = nil
	}
	if err := model.Update(ctx, row, values); err != nil {
		return refuseTaken(err)
	}
	if form.Password != "" {
		return revokeTokens(ctx, row.ID)
	}
	return nil
}

// register creates a self-serve member that must verify email before using the account.
func register(ctx context.Context, name, email, password string) (Member, error) {
	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return Member{}, err
	}
	row := Member{
		Name: name, Email: email, Password: hashed, Status: StatusActive,
	}
	err = createWithinQuota(ctx, &row)
	return row, refuseTaken(err)
}

// createWithinQuota saves a new member unless the plan's limit is reached (errLimit).
func createWithinQuota(ctx context.Context, row *Member) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := assertMemberQuota(ctx); err != nil {
			return err
		}
		return model.Create(ctx, row)
	})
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
		return revokeTokens(ctx, row.ID)
	}
	return nil
}

const emailTaken = "That email is already in use."

func emailUnique(ignoreID int64) model.UniqueRule[Member] {
	unique := model.Unique[Member]().Message(emailTaken)
	if ignoreID > 0 {
		return unique.Ignore(ignoreID)
	}
	return unique
}
