package support

import (
	"context"
	"errors"

	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/tenancy"
)

// VisitorRatingStore records a visitor's rating of their chat once it ended.
func VisitorRatingStore(r *web.Request) *web.Response {
	form, err := r.Validate[RatingForm]()
	if err != nil {
		return web.Fail(err)
	}
	c, err := visitorConversation(r)
	if err != nil {
		return web.Fail(err)
	}
	return rated(r, rateLatest(r, c, form), "public.support.show")
}

// HelpRatingStore records a tenant user's rating of their Help chat.
func HelpRatingStore(r *web.Request) *web.Response {
	form, err := r.Validate[RatingForm]()
	if err != nil {
		return web.Fail(err)
	}
	who, stop := requesterOf(r)
	if stop != nil {
		return stop
	}
	platform := tenancy.AsPlatform(r)
	c, err := latestHelp(platform, who, false)
	if err != nil {
		return web.Fail(err)
	}
	return rated(r, rateLatest(platform, c, form), "support.help.show")
}

func rateLatest(ctx context.Context, c *Conversation, form RatingForm) error {
	if c == nil {
		return errNotRateable
	}
	return saveRating(ctx, c, &form)
}

func rated(r *web.Request, err error, route string) *web.Response {
	if errors.Is(err, errNotRateable) {
		return i18n.InvalidText(r, "rating", i18n.TextOf(err))
	}
	if err != nil {
		return web.Fail(err)
	}
	i18n.Flash(r, "status", "Thanks for your feedback.")
	return web.RedirectRoute(route)
}
