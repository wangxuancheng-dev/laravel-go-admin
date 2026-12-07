package sms

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"app/models"
)

// Phone is the verified number an account signs in and resets its password
// with. One number belongs to one account.
type Phone struct {
	ID         int64     `json:"id"`
	UserID     int64     `json:"user_id"`
	Phone      string    `json:"phone"`
	VerifiedAt time.Time `json:"verified_at"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (Phone) TableName() string { return "sms_phones" }

func createPhonesTable(ctx context.Context) error {
	return schema.Create(ctx, "sms_phones", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("phone")
		table.Timestamp("verified_at")
		table.Timestamps()

		table.Unique("user_id")
		table.Unique("phone")
	})
}

// userByPhone returns the active account that verified phone, or nil.
func userByPhone(ctx context.Context, phone string) (*models.User, error) {
	row, err := model.Query[Phone]().Where("phone", "=", phone).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	user, err := model.Query[models.User]().WhereNull("deleted_at").Where("id", "=", row.UserID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &user, nil
}

func phoneOf(ctx context.Context, userID int64) (string, error) {
	row, err := model.Query[Phone]().Where("user_id", "=", userID).First(ctx)
	if db.IsNotFound(err) {
		return "", nil
	}

	return row.Phone, err
}

// bind makes phone the account's number, replacing its old one. It reports
// false when another active account holds the number.
func bind(ctx context.Context, userID int64, phone string) (bool, error) {
	owner, err := userByPhone(ctx, phone)
	if err != nil {
		return false, err
	}
	if owner != nil && owner.ID != userID {
		return false, nil
	}

	// A number left behind by a deleted account is free again.
	if _, err := model.Query[Phone]().Where("phone", "=", phone).Where("user_id", "!=", userID).Delete(ctx); err != nil {
		return false, err
	}
	if _, err := model.Query[Phone]().Where("user_id", "=", userID).Delete(ctx); err != nil {
		return false, err
	}

	row := Phone{UserID: userID, Phone: phone, VerifiedAt: date.Now(ctx)}
	return true, model.Create(ctx, &row)
}

func unbind(ctx context.Context, userID int64) error {
	_, err := model.Query[Phone]().Where("user_id", "=", userID).Delete(ctx)
	return err
}

// mask hides the middle of a number: +86138****8000.
func mask(phone string) string {
	if len(phone) < 8 {
		return phone
	}

	return phone[:len(phone)-8] + strings.Repeat("*", 4) + phone[len(phone)-4:]
}
