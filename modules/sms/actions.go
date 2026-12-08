package sms

import (
	"context"
	"errors"
	"strconv"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/internal/tenancy"
	smsplugin "plugins/sms"
)

const (
	purposeLogin = "login"
	purposeReset = "reset"
	purposeBind  = "bind"

	codeLifetime = 5 * time.Minute
	codeAttempts = 5

	invalidCode = "The code is invalid or has expired."
	codeSent    = "If that number is registered, we've texted it a code."
)

// codesFor names the cache keys of the code pending for subject, scoped to
// the tenant or console, so a code asked for in one workspace never opens
// another.
func codesFor(ctx context.Context, purpose, subject string) smsplugin.Codes {
	key := tenancy.Key(ctx, "sms:"+purpose+":"+subject)
	return smsplugin.Codes{
		Store: codeStore{},
		Key:   key, AttemptsKey: key + ":attempts", TTL: codeLifetime, MaxAttempts: codeAttempts,
	}
}

// codeStore gives the package the tenant's cache.
type codeStore struct{}

func (s codeStore) Get(ctx context.Context, key string) (string, bool, error) {
	return tenancy.Cache(ctx).Get[string](ctx, key)
}

func (s codeStore) Put(ctx context.Context, key, value string, ttl time.Duration) error {
	return tenancy.Cache(ctx).Put(ctx, key, value, ttl)
}

func (s codeStore) Pull(ctx context.Context, key string) (string, bool, error) {
	return tenancy.Cache(ctx).Pull[string](ctx, key)
}

func (s codeStore) Forget(ctx context.Context, key string) error {
	return tenancy.Cache(ctx).Forget(ctx, key)
}

func (s codeStore) Increment(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	return tenancy.Cache(ctx).IncrementOrAdd(ctx, key, 1, ttl)
}

func bindSubject(userID int64, phone string) string {
	return strconv.FormatInt(userID, 10) + ":" + phone
}

// sendCode issues a code and texts it. A failed text discards the code, so a
// number that was never reached holds nothing pending.
func sendCode(ctx context.Context, purpose, subject, phone string) error {
	codes := codesFor(ctx, purpose, subject)
	code, err := codes.Issue(ctx)
	if err != nil {
		return err
	}
	if err := smsplugin.From(ctx).SendCode(ctx, phone, code); err != nil {
		_ = codes.Discard(ctx)
		return err
	}

	return nil
}

// textCode sends a code and answers as a form: the gateway's failure is
// reported to operators and shown to the person as one line, never as its
// own message.
func textCode(ctx context.Context, purpose, subject, phone string) *web.Response {
	if err := sendCode(ctx, purpose, subject, phone); err != nil {
		laravel.Report(ctx, err)
		return web.Invalid("phone", "We couldn't send the text message. Try again in a few minutes.")
	}

	return nil
}

// throttleSend limits how often one number, and one address, may ask for a
// code. It counts before anyone looks the number up, so an unregistered
// number is limited exactly like a registered one.
func throttleSend(r *web.Request, phone string) *web.Response {
	perPhone := tenancy.Key(r, "sms-send:"+phone)
	perIP := tenancy.Key(r, "sms-send-ip:"+r.IP())

	if _, err := rate.Attempt(r, perPhone, rate.PerMinute(1), rate.PerHour(5)); err != nil {
		return tooMany(err)
	}
	if _, err := rate.Attempt(r, perIP, rate.PerHour(20)); err != nil {
		return tooMany(err)
	}

	return nil
}

// throttleCheck limits wrong codes from one address, on top of the limit on
// each code.
func throttleCheck(r *web.Request, phone string) *web.Response {
	key := tenancy.Key(r, "sms-check:"+phone+"|"+r.IP())
	if _, err := rate.Attempt(r, key, rate.PerMinute(10)); err != nil {
		return tooMany(err)
	}

	return nil
}

func tooMany(err error) *web.Response {
	if over, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
		return web.Fail(over.On("phone", "Too many text messages requested. Please try again later."))
	}

	return web.Fail(err)
}

// normalized returns phone in E.164 form for a form field that has already
// passed validPhone.
func normalized(ctx context.Context, phone string) string {
	number, _ := smsplugin.From(ctx).NormalizePhoneContext(ctx, phone)
	return number
}

func validPhone(ctx context.Context, field validation.Field) error {
	if value := field.String(); value != "" {
		if _, err := smsplugin.From(ctx).NormalizePhoneContext(ctx, value); err != nil {
			return field.Fail(err.Error())
		}
	}

	return nil
}

func loginEnabled(ctx context.Context) bool {
	p := smsplugin.From(ctx)
	cfg := p.ConfigFor(ctx)
	return cfg.Enabled() && cfg.Login && cfg.CodeTemplate != ""
}

func resetEnabled(ctx context.Context) bool {
	p := smsplugin.From(ctx)
	cfg := p.ConfigFor(ctx)
	return cfg.Enabled() && cfg.PasswordReset && cfg.CodeTemplate != ""
}
