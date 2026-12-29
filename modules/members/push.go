package members

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/i18n"
	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/orders"
	"app/modules/settings"
)

// pushBodyLimit keeps a notification under the 4 KB every service allows.
const pushBodyLimit = 200

// Push queues a notification, in ctx's language, to every phone the member is
// signed in on; tapping it opens path on the visitors' site.
func Push(ctx context.Context, memberID int64, title, body i18n.Text, path string) error {
	if module.MemberPusher() == nil {
		return nil
	}
	ids, err := model.Query[Token]().Where("member_id", "=", memberID).WhereNotNull("push_token").
		Where("expires_at", ">", date.Now(ctx)).Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}
	// One job per phone, so a retry never repeats what another phone got.
	for _, id := range ids {
		job := SendPush{TokenID: id, Title: title.In(ctx), Body: str.Limit(body.In(ctx), pushBodyLimit), Path: path}
		if _, err := tenancy.Dispatch(ctx, job); err != nil {
			return err
		}
	}
	return nil
}

// SendPush delivers one notification to the phone that holds a Token.
type SendPush struct {
	tenancy.Job
	TokenID int64  `json:"token_id"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	Path    string `json:"path"`
}

func (SendPush) JobName() string { return "members.send-push" }

func (SendPush) JobOptions() queue.Options {
	return queue.Options{Tries: 3, Backoff: []time.Duration{10 * time.Second, time.Minute}, Timeout: time.Minute}
}

func (j SendPush) Handle(ctx context.Context) error {
	pusher := module.MemberPusher()
	token, err := model.Query[Token]().Find(ctx, j.TokenID)
	if db.IsNotFound(err) || err == nil && (pusher == nil || token.PushToken == nil) {
		return nil
	}
	if err != nil {
		return err
	}
	err = pusher.Send(ctx, *token.PushProvider, *token.PushToken, module.PushMessage{Title: j.Title, Body: j.Body, Path: j.Path})
	if errors.Is(err, module.ErrPushGone) {
		// Only that address: the app may have registered a new one meanwhile.
		return forgetDevice(ctx, *token.PushToken)
	}
	return err
}

func forgetDevice(ctx context.Context, pushToken string) error {
	_, err := db.Table("member_tokens").WhereEq("push_token", pushToken).
		Update(ctx, db.Values{"push_provider": nil, "push_token": nil})
	return err
}

func pushOrderPaid(ctx context.Context, e orders.Paid) error {
	if e.Order.MemberID == nil {
		return nil
	}
	in := i18n.WithLocale(ctx, settings.DefaultLocale(ctx))
	return Push(in, *e.Order.MemberID, i18n.Key("Payment received"),
		i18n.Key("Your order :number is paid.", "number", e.Order.Number), "/members/orders/"+e.Order.Number)
}

type DeviceForm struct {
	Provider string `json:"provider"`
	Token    string `json:"token"`
}

func (f *DeviceForm) Rules() validation.Rules {
	var providers []string
	if pusher := module.MemberPusher(); pusher != nil {
		providers = pusher.Providers
	}
	return validation.For(f,
		rule.Field(&f.Provider, rule.Required, rule.In(providers...)),
		rule.Field(&f.Token, rule.Required, rule.Max(500)),
	)
}

// DeviceUpdate registers the phone the member's app runs on for notifications.
func DeviceUpdate(r *web.Request) *web.Response {
	plain := r.CookieValue(rememberCookie(r))
	if plain == "" {
		return web.Abort(http.StatusConflict)
	}
	return updateDevice(r, tokenHash(plain))
}

// AppDeviceUpdate is DeviceUpdate for an app that signs in with a bearer token.
func AppDeviceUpdate(r *web.Request) *web.Response {
	return updateDevice(r, currentToken(r).Hash)
}

func updateDevice(r *web.Request, hash string) *web.Response {
	form, err := r.Validate[DeviceForm]()
	if err != nil {
		return web.Fail(err)
	}
	push := strings.TrimSpace(form.Token)
	err = db.Transaction(r, func(ctx context.Context) error {
		// A phone that changed hands stops getting its last member's notifications.
		if err := forgetDevice(ctx, push); err != nil {
			return err
		}
		_, err := db.Table("member_tokens").WhereEq("hash", hash).
			Update(ctx, db.Values{"push_provider": form.Provider, "push_token": push})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
