package wallet

import (
	"errors"

	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/internal/i18n"
)

// inputError carries catalog English (pass i18n.Msg), so i18n.Fail can
// translate it on the way out.
func inputError(field, message string) error {
	return &web.InputError{Fields: validation.Errors{{Field: field, Messages: []string{message}}}}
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
