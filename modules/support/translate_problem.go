package support

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/ai"
	"go.laravel.com/date"
	"go.laravel.com/httpclient"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/tenancy"
)

const problemKey = "support:translation-problem"

// translationProblem is why the console's latest translation failed, stored
// until one works, since those made in the background fail unseen.
type translationProblem struct {
	Reason i18n.Text `json:"reason"`
	At     time.Time `json:"at"`
}

// ProblemView is a translationProblem in the reader's language.
type ProblemView struct {
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

// noteTranslation remembers why a translation failed, or that one worked.
func noteTranslation(ctx context.Context, failed error) {
	store := tenancy.Cache(ctx)
	if failed == nil {
		if err := store.Forget(ctx, problemKey); err != nil {
			laravel.Report(ctx, err)
		}
		return
	}
	p := translationProblem{Reason: whyFailed(failed), At: date.Now(ctx)}
	if err := store.Put(ctx, problemKey, p, 7*24*time.Hour); err != nil {
		laravel.Report(ctx, err)
	}
}

// currentProblem is why translations fail now, or nil while they work or
// no provider is set.
func currentProblem(ctx context.Context, s Settings) (*ProblemView, error) {
	if s.AIProvider == "" {
		return nil, nil
	}
	p, ok, err := tenancy.Cache(ctx).Get[translationProblem](ctx, problemKey)
	if err != nil || !ok {
		return nil, err
	}
	return &ProblemView{Reason: p.Reason.In(ctx), At: p.At}, nil
}

// whyFailed says what to fix after a provider's error.
func whyFailed(err error) i18n.Text {
	if own, ok := errors.AsType[*i18n.Error](err); ok {
		return i18n.TextOf(own)
	}
	if _, ok := errors.AsType[*ai.InsufficientCreditsError](err); ok {
		return i18n.Key("The translation provider's account is out of credit.")
	}
	if _, ok := errors.AsType[*ai.RateLimitedError](err); ok {
		return i18n.Key("The translation provider is refusing requests for now: too many, or over its quota.")
	}
	if _, ok := errors.AsType[*ai.OverloadedError](err); ok {
		return i18n.Key("The translation provider is overloaded. Try again later.")
	}
	status, message := 0, ""
	if e, ok := errors.AsType[*ai.ProviderError](err); ok {
		status, message = e.Status, e.Message
	} else if e, ok := errors.AsType[*httpclient.StatusError](err); ok {
		status = e.Response.Status
	}
	if status == 0 && message != "" {
		return i18n.Key("The translation provider failed: :message", "message", str.Limit(message, 200))
	}
	switch status {
	case 0:
		return i18n.Key("The translation provider can't be reached. Check the server's network and the base URL.")
	case http.StatusUnauthorized, http.StatusForbidden:
		return i18n.Key("The translation provider refused the API key. Check it in Settings.")
	case http.StatusNotFound:
		return i18n.Key("The translation provider doesn't know this model or address. Check the model and base URL in Settings.")
	case http.StatusTooManyRequests:
		return i18n.Key("The translation provider is refusing requests for now: too many, or over its quota.")
	case 456: // DeepL's own status.
		return i18n.Key("The translation provider's account is out of credit.")
	}
	if message == "" {
		return i18n.Key("The translation provider answered with error :status.", "status", strconv.Itoa(status))
	}
	return i18n.Key("The translation provider answered with error :status: :message", "status", strconv.Itoa(status), "message", str.Limit(message, 200))
}

// TranslationTestStore tries the saved provider with a short text, for
// those who set it up.
func TranslationTestStore(r *web.Request) *web.Response {
	back := web.RedirectRoute(routeName(r, "support.settings.edit"))
	text, err := translateText(r, "Hello, how can I help you?", "fr")
	switch {
	case err != nil:
		i18n.FlashText(r, "error", whyFailed(err))
	case text == "":
		i18n.Flash(r, "error", "The translation provider answered with nothing.")
	default:
		i18n.Flash(r, "status", "Translation works: :text", "text", text)
	}
	return back
}
