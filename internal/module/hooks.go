package module

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/mail"
	"go.laravel.com/web"

	"app/internal/i18n"
)

// The hooks below are how plugins (docs/plugins.md) reach the app's login,
// alerts, mail and pages. Foundation code reads them and never names a plugin.

// GroupChannel posts team alerts, such as a plan ending, to group chats.
type GroupChannel struct {
	// Channel names the notification channel the posts go through.
	Channel string
	// Workspace loads the current workspace's groups. Optional, for a
	// channel that only the operators use.
	Workspace func(ctx context.Context) (GroupRoutes, error)
	// Operators loads the platform operators' groups from platform Settings
	// (send-time). Optional, for a channel only workspaces use.
	Operators func(ctx context.Context) (GroupRoutes, error)
	// Message is the channel's post for an alert.
	Message func(title, body string) any
}

// GroupRoutes are where a channel posts each alert: the group for its alert
// type (Console.GroupAlerts) in ByAlert, else Default. A nil route posts
// nothing. Routes must be comparable, such as structs of strings.
type GroupRoutes struct {
	Default any
	ByAlert map[string]any
}

// For returns the route for alert, or nil.
func (r GroupRoutes) For(alert string) any {
	if route, ok := r.ByAlert[alert]; ok {
		return route
	}
	return r.Default
}

// All lists every route once, Default first, such as for a test message.
func (r GroupRoutes) All() []any {
	var all []any
	if r.Default != nil {
		all = append(all, r.Default)
	}
	for _, alert := range slices.Sorted(maps.Keys(r.ByAlert)) {
		if route := r.ByAlert[alert]; route != nil && !slices.Contains(all, route) {
			all = append(all, route)
		}
	}
	return all
}

// CheckOperatorGroups is kept for bootstrap compatibility. Operator alert
// routes are saved in platform Settings and validated on that form.
func CheckOperatorGroups(env *config.Env) error {
	_ = env
	return nil
}

// LoginProvider is a social login each workspace can point at an app of its
// own. The platform console uses Settings (else install env) for the same
// provider shape.
type LoginProvider struct {
	// Providers are the provider names it serves, as in /auth/{provider}.
	Providers []string
	// Workspace returns the current workspace's own app for provider: nil
	// when it has none.
	Workspace func(ctx context.Context, provider string) (*WorkspaceLogin, error)
	// Platform, when set, runs the platform console's login for provider
	// from platform Settings (else env), for a provider the framework's
	// social.OAuth2 can't serve (a non-standard token endpoint). Nil leaves
	// the login to the registered social provider.
	Platform func(ctx context.Context, provider string) (*WorkspaceLogin, error)
	// Refused, when set, explains a login refused for want of a trusted
	// email; an empty result keeps the default message.
	Refused func(profile *social.Profile) i18n.Text
}

// WorkspaceLogin runs the OAuth flow with a workspace's own app.
type WorkspaceLogin struct {
	Label    string
	Redirect func(r *web.Request) *web.Response
	User     func(r *web.Request) (*social.Profile, error)
}

// PhoneCodes texts one-time codes, so a feature can sign people in by phone
// without naming the SMS plugin.
type PhoneCodes struct {
	// Ready reports whether the current workspace can text codes now.
	Ready func(ctx context.Context) bool
	// Normalize returns phone in E.164 form, or an error whose words reach
	// people.
	Normalize func(ctx context.Context, phone string) (string, error)
	// Send texts phone a code for purpose, after the hook's own limits on
	// how often a number and an address may ask; a non-nil response is the
	// form error to answer with.
	Send func(r *web.Request, purpose, phone string) *web.Response
	// Check spends the code texted to phone for purpose: false when it is
	// wrong or expired.
	Check func(ctx context.Context, purpose, phone, code string) (bool, error)
}

// MemberPush sends notifications to members' phones, so a feature can reach
// them without naming the push plugin.
type MemberPush struct {
	// Providers are the services devices may register with.
	Providers []string
	// Send delivers m to one device, and does nothing when the current
	// workspace hasn't set provider up. It returns ErrPushGone once the device
	// takes no more notifications (the app was removed, say).
	Send func(ctx context.Context, provider, token string, m PushMessage) error
}

// ErrPushGone reports a device token that will never work again.
var ErrPushGone = errors.New("module: the device takes no more notifications")

// PushMessage is a notification in the language its reader gets it in. Path is
// the visitors' page tapping it opens.
type PushMessage struct {
	Title string
	Body  string
	Path  string
}

// WorkspaceMail sends a workspace's email through a server of its own.
// handled is false when the workspace has none (or its plan doesn't allow
// one), and the platform's mailer sends the email instead.
type WorkspaceMail func(ctx context.Context, email *mail.Email) (handled bool, err error)

// PlatformMail sends through SMTP accounts saved on the platform console
// (Settings). handled is false when none are configured, and MAIL_MAILER
// (including env SMTP_*) sends instead.
type PlatformMail func(ctx context.Context, email *mail.Email) (handled bool, err error)

// PaymentCredentialField is one admin input for a channel's merchant config.
// Keys should use the shared vocabulary (merchant_sn, app_id, api_secret,
// gateway, private_key, platform_public_key, serial_no); MapCredential remaps.
type PaymentCredentialField struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Secret    bool   `json:"secret"`
	Required  bool   `json:"required"`
	Multiline bool   `json:"multiline"`
}

// PaymentProvider is a payment channel a plugin registers. The payment core
// (modules/payments) owns records, amount checks and idempotency; the
// provider only talks to the channel. Capabilities lists optional verbs such
// as "portal", "refund", "query", "payout" and "balance".
type PaymentProvider struct {
	Name         string
	Capabilities []string
	// AmountScale converts major units to the channel's minor unit (fen=100).
	// Zero means 1 (no scaling).
	AmountScale int64
	// CatalogPriced marks a channel that charges a price it keeps itself
	// (Stripe prices, App Store products) rather than an amount the app
	// sends, so its paid notices needn't carry an amount to check.
	CatalogPriced bool
	// CredentialFields drives the credentials admin form. Empty means the
	// channel uses install env only (e.g. Stripe) and needs no DB secrets.
	CredentialFields []PaymentCredentialField
	Enabled          func() bool
	// Configured reports whether the provider is ready for ctx (e.g. a
	// platform credential is saved). When set, payments prefer it over
	// Enabled for runtime checks.
	Configured func(ctx context.Context) bool
	// MapCredential turns a decrypted credential config into checkout/payout
	// Params. Nil copies every config key as-is.
	MapCredential func(cfg map[string]string) map[string]string
	Checkout      func(ctx context.Context, req PaymentCheckout) (PaymentCheckoutResult, error)
	Notify        func(r *web.Request) (PaymentNotifyResult, error)
	Query         func(ctx context.Context, req PaymentQuery) (PaymentQueryResult, error)
	Payout        func(ctx context.Context, req PaymentPayout) (PaymentPayoutResult, error)
	PayoutNotify  func(r *web.Request) (PaymentNotifyResult, error)
	PayoutQuery   func(ctx context.Context, req PaymentQuery) (PaymentQueryResult, error)
	Balance       func(ctx context.Context) ([]PaymentBalance, error)
	// Refund returns money for a paid collect. Nil when the channel has no
	// refund API: the core then only records a manual refund. A refund left
	// without a final answer is sent again with the same RefundID, which must
	// not pay twice; errors follow ErrRefused.
	Refund func(ctx context.Context, req PaymentRefund) (PaymentRefundResult, error)
	// Reconcile returns the channel's own statement of orders in a window.
	Reconcile func(ctx context.Context, req PaymentReconcile) ([]PaymentReconcileItem, error)
	// PayoutConfirm answers the channel's "did this payout come from you?" check.
	PayoutConfirm func(r *web.Request) (PaymentNotifyResult, error)
	Portal        func(ctx context.Context, customerID, returnURL string) (PaymentCheckoutResult, error)
	CustomerURL   func(customerID string) string
	// PricesURL links to the provider dashboard price list (create / browse).
	PricesURL func() string
	// Invoices lists the customer's invoices, newest first.
	Invoices func(ctx context.Context, customerID string) ([]PaymentInvoice, error)
	// Prices lists active recurring catalog prices for plan / add-on selects.
	Prices func(ctx context.Context) ([]PaymentPrice, error)
	// Price fetches one catalog price by ID (including inactive).
	Price func(ctx context.Context, id string) (PaymentPrice, error)
}

// PaymentPrice is one subscription catalog price for admin selects.
// UnitAmount is in the currency's minor unit (cents for USD).
type PaymentPrice struct {
	ID          string `json:"id"`
	Currency    string `json:"currency"`
	UnitAmount  int64  `json:"unit_amount"`
	Nickname    string `json:"nickname"`
	ProductName string `json:"product_name"`
	Interval    string `json:"interval"`
}

// PaymentInvoice is one provider invoice as the billing page lists it.
// Amount is in the currency's minor unit (cents).
type PaymentInvoice struct {
	ID        string    `json:"id"`
	Number    string    `json:"number"`
	Status    string    `json:"status"`
	Currency  string    `json:"currency"`
	Amount    int64     `json:"amount"`
	CreatedAt time.Time `json:"created_at"`
	// HostedURL is the provider's invoice page; PDFURL downloads it.
	HostedURL string `json:"hosted_url"`
	PDFURL    string `json:"pdf_url"`
}

// PaymentRefund is what the core passes a provider to return money. Amount is
// in the same unit as the payment row.
type PaymentRefund struct {
	PaymentID   int64
	RefundID    int64
	Provider    string
	ProviderRef string
	Amount      int64
	Currency    string
	Reason      string
	Metadata    map[string]string
}

// PaymentRefundResult is the channel's accept of a refund; Status is
// "refunded" or "pending".
type PaymentRefundResult struct {
	ProviderRef string
	Status      string
	Raw         map[string]string
}

// PaymentReconcile asks a provider for its statement of a time window.
type PaymentReconcile struct {
	From, To time.Time
	Currency string
	Params   map[string]string
}

// PaymentReconcileItem is one order on a provider's statement.
type PaymentReconcileItem struct {
	Kind        string // collect, payout or refund
	ProviderRef string
	MerchantSn  string
	Status      string
	Amount      int64
	Fee         int64
	Currency    string
}

// PaymentQuery looks up a collect or payout by our id or the provider's ref.
type PaymentQuery struct {
	PaymentID   int64
	ProviderRef string
	MerchantSn  string // our idempotency / merchant order sn
	Params      map[string]string
}

// PaymentQueryResult is the channel's view of an order.
type PaymentQueryResult struct {
	ProviderRef string
	Status      string // paid, failed, pending, succeed, …
	Amount      int64
	Currency    string
	PaidAmount  int64
	Fee         int64
	Raw         map[string]string
}

// PaymentPayout is what the core passes a provider to start a disbursement.
type PaymentPayout struct {
	ID          int64
	Provider    string
	Source      string
	SourceID    string
	Amount      int64
	Currency    string
	Metadata    map[string]string
	CallbackURL string
	Params      map[string]string // account_type, account_no, account_name, bank_code…
}

// ErrRefused marks an error from Payout or Refund as a definite no: no money
// moved or will. Any other error (such as a timeout) leaves the payout or
// refund in progress, since it may have gone through: a payout until its
// callback or PayoutQuery settles it, a refund until it is sent again.
var ErrRefused = errors.New("refused by the channel")

// RefusedUnless marks err with ErrRefused unless it is noAnswer, the channel
// client's error for a request whose outcome is unknown.
func RefusedUnless(noAnswer, err error) error {
	if err == nil || errors.Is(err, noAnswer) {
		return err
	}
	return refusedError{err}
}

type refusedError struct{ error }

func (refusedError) Is(target error) bool { return target == ErrRefused }
func (e refusedError) Unwrap() error      { return e.error }

// PaymentPayoutResult is the channel's accept of a payout create.
type PaymentPayoutResult struct {
	ProviderRef string
	Raw         map[string]string
}

// PaymentBalance is one currency balance on the channel.
type PaymentBalance struct {
	Currency          string
	AvailableAmount   int64
	UnsettledAmount   int64
	UnavailableAmount int64
}

// PaymentCheckout is what the core passes a provider to start a charge.
type PaymentCheckout struct {
	ID         int64
	Provider   string
	Source     string
	SourceID   string
	Amount     int64
	Currency   string
	Metadata   map[string]string
	SuccessURL string
	CancelURL  string
	CustomerID string
	// Params holds provider-specific keys the consumer set (price_id, plan…).
	Params map[string]string
}

// PaymentCheckoutResult tells the page how to collect payment.
type PaymentCheckoutResult struct {
	Kind        string // "redirect", "qrcode" or "params"
	URL         string
	QRCode      string
	Params      map[string]string
	ProviderRef string
}

// PaymentNotifyResult is a verified callback: payment row updates plus the
// HTTP body the provider expects. Subscription-only events may return no
// Updates and still set Response.
type PaymentNotifyResult struct {
	Updates []PaymentUpdate
	// Refunds settle refunds the channel reports asynchronously.
	Refunds  []PaymentRefundUpdate
	Response *web.Response
}

// PaymentRefundUpdate applies one refunded / failed transition to a refund
// the core started, found by the ProviderRef the channel's Refund returned.
type PaymentRefundUpdate struct {
	Provider    string // scopes the provider_ref lookup to this channel
	ProviderRef string
	Status      string // "refunded" or "failed"
	// Amount, when non-zero, must equal the refund's amount.
	Amount int64
	Error  string
}

// PaymentUpdate applies one paid / failed transition through the payment core.
type PaymentUpdate struct {
	PaymentID   int64
	Provider    string // when set, provider_ref lookups are scoped to this channel
	ProviderRef string
	Status      string // "paid" or "failed"
	// PaidAmount is what the channel says was paid, in minor units; a paid
	// update must carry it and it must equal the payment's amount, unless
	// the provider is CatalogPriced.
	PaidAmount int64
	Metadata   map[string]string
}

// Section is a part a module adds to a console page, such as a form on
// Settings. The page renders modules/<module>/<page>.tsx with
// the props, and leaves the section out while Props returns nil.
type Section struct {
	// Page is "settings", "login-security", "profile", or, for signed-out
	// visitors, "login" or "forgot-password".
	Page string
	// Label is the English UI string for Settings nav (and similar). Empty
	// falls back to the module name.
	Label string
	Props func(r *web.Request) (any, error)
}

// SectionProps is one section as a page receives it.
type SectionProps struct {
	Module string `json:"module"`
	Label  string `json:"label,omitempty"`
	Props  any    `json:"props"`
}

// Check is one self-check a module adds to a console's system check, such as
// testing the mail servers a plugin sends through. Run returns a note on
// success; its error is shown to operators as-is.
type Check struct {
	Group string
	Name  string
	Run   func(ctx context.Context) (note i18n.Text, err error)
}

// Checks returns the self-checks modules add to scope's console.
func Checks(scope Scope) []Check {
	var all []Check
	for _, m := range registered {
		all = append(all, m.console(scope).Checks...)
	}
	return all
}

// Packages builds the framework packages every module installs. Each call
// builds new ones, so applications never share a package's state.
func Packages() []laravel.Package {
	var all []laravel.Package
	for _, m := range registered {
		if m.Packages != nil {
			all = append(all, m.Packages()...)
		}
	}
	return all
}

// Configure runs every module's Configure hook, from the application's
// Configure option.
func Configure(cfg *config.Config, env *config.Env) {
	for _, m := range registered {
		if m.Configure != nil {
			m.Configure(cfg, env)
		}
	}
}

func GroupChannels() []GroupChannel {
	var all []GroupChannel
	for _, m := range registered {
		all = append(all, m.GroupChannels...)
	}
	return all
}

// GroupAlerts are the alert types posted to group chats in scope's console,
// which a channel may send to separate groups.
func GroupAlerts(scope Scope) []string {
	var all []string
	for _, m := range registered {
		all = append(all, m.console(scope).GroupAlerts...)
	}
	return all
}

func LoginProviders() []LoginProvider {
	var all []LoginProvider
	for _, m := range registered {
		all = append(all, m.LoginProviders...)
	}
	return all
}

// LoginProviderFor returns the hook serving provider, or nil.
func LoginProviderFor(provider string) *LoginProvider {
	for _, m := range registered {
		for i, hook := range m.LoginProviders {
			for _, p := range hook.Providers {
				if p == provider {
					return &m.LoginProviders[i]
				}
			}
		}
	}
	return nil
}

// PhoneTexter returns the installed phone code hook, or nil.
func PhoneTexter() *PhoneCodes {
	for _, m := range registered {
		if m.PhoneCodes != nil {
			return m.PhoneCodes
		}
	}
	return nil
}

// MemberPusher returns the installed member push hook, or nil.
func MemberPusher() *MemberPush {
	for _, m := range registered {
		if m.MemberPush != nil {
			return m.MemberPush
		}
	}
	return nil
}

// WorkspaceMailer returns the installed workspace mail hook, or nil.
func WorkspaceMailer() WorkspaceMail {
	for _, m := range registered {
		if m.WorkspaceMail != nil {
			return m.WorkspaceMail
		}
	}
	return nil
}

// PlatformMailer returns the installed platform mail hook, or nil.
func PlatformMailer() PlatformMail {
	for _, m := range registered {
		if m.PlatformMail != nil {
			return m.PlatformMail
		}
	}
	return nil
}

func PaymentProviders() []PaymentProvider {
	var all []PaymentProvider
	for _, m := range registered {
		all = append(all, m.PaymentProviders...)
	}
	return all
}

// PaymentProviderNamed returns the payment channel named name, or nil.
func PaymentProviderNamed(name string) *PaymentProvider {
	for _, m := range registered {
		for i, p := range m.PaymentProviders {
			if p.Name == name {
				return &m.PaymentProviders[i]
			}
		}
	}
	return nil
}

// Sections loads the sections modules add to page in scope's console, in
// module order.
func Sections(r *web.Request, scope Scope, page string) ([]SectionProps, error) {
	all := []SectionProps{}
	for _, m := range registered {
		for _, section := range m.console(scope).Sections {
			if section.Page != page {
				continue
			}
			props, err := section.Props(r)
			if err != nil {
				return nil, fmt.Errorf("module %s: %s section: %w", m.Name, page, err)
			}
			if props != nil {
				label := section.Label
				if label == "" {
					label = m.Name
				}
				all = append(all, SectionProps{Module: m.Name, Label: label, Props: props})
			}
		}
	}
	return all, nil
}

func checkHooks(m Module) {
	if m.WorkspaceMail != nil && WorkspaceMailer() != nil {
		panic(fmt.Sprintf("module: %q adds a second workspace mailer", m.Name))
	}
	if m.PlatformMail != nil && PlatformMailer() != nil {
		panic(fmt.Sprintf("module: %q adds a second platform mailer", m.Name))
	}
	if m.PhoneCodes != nil && PhoneTexter() != nil {
		panic(fmt.Sprintf("module: %q adds a second phone code sender", m.Name))
	}
	if m.MemberPush != nil && MemberPusher() != nil {
		panic(fmt.Sprintf("module: %q adds a second member push sender", m.Name))
	}
	for _, hook := range m.LoginProviders {
		for _, p := range hook.Providers {
			if LoginProviderFor(p) != nil {
				panic(fmt.Sprintf("module: %q serves login provider %q twice", m.Name, p))
			}
		}
	}
	for _, p := range m.PaymentProviders {
		if PaymentProviderNamed(p.Name) != nil {
			panic(fmt.Sprintf("module: %q serves payment provider %q twice", m.Name, p.Name))
		}
	}
}
