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

// refusal is a request the person can see and act on (already handled, wrong
// product), as opposed to a fault; key names its catalog message.
type refusal struct{ key string }

func (e refusal) Error() string { return i18n.En(e.key) }

// flashFailure shows a refusal as its own message and anything else, such as
// a payout channel error, inside the fallback key's {detail}.
func flashFailure(r *web.Request, err error, fallback string) {
	if ref, ok := errors.AsType[refusal](err); ok {
		i18n.Flash(r, "error", ref.key)
		return
	}
	i18n.Flash(r, "error", fallback, "detail", err.Error())
}
