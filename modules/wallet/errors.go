package wallet

import (
	"errors"

	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/internal/i18n"
)

// inputError carries English, which the error Render hook
// translates on the way out.
func inputError(field, message string) error {
	return &web.InputError{Fields: validation.Errors{{Field: field, Messages: []string{message}}}}
}

// balanceError puts ErrInsufficientBalance on the form's amount.
func balanceError(err error) error {
	if errors.Is(err, ErrInsufficientBalance) {
		return inputError("amount", "Amount exceeds the available balance.")
	}
	return err
}

// refused is balanceError for a request already sent for approval, which has
// no form to put the error on.
func refused(err error) error {
	if errors.Is(err, ErrInsufficientBalance) {
		return i18n.NewError("Amount exceeds the available balance.")
	}
	return err
}

// flashFailure shows a refusal (an *i18n.Error: a request the person can see
// and act on, such as one already handled) as its own message, and anything
// else, such as a payout channel error, inside the fallback key's {detail}.
func flashFailure(r *web.Request, err error, fallback string) {
	if refused, ok := errors.AsType[*i18n.Error](err); ok {
		i18n.FlashText(r, "error", refused.Text)
		return
	}
	i18n.Flash(r, "error", fallback, "detail", err.Error())
}
