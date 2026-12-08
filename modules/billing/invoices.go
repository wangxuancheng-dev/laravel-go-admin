package billing

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/module"
	"app/internal/tenancy"
	"app/modules/payments"
)

// Invoices lists the workspace's Stripe invoices.
func Invoices(r *web.Request) *web.Response {
	invoices := []module.PaymentInvoice{}
	failed := false
	if t := tenancy.From(r).Tenant; t != nil && t.StripeCustomerID != nil && *t.StripeCustomerID != "" &&
		payments.Enabled(r, paymentProvider) {
		list, err := payments.Invoices(r, paymentProvider, *t.StripeCustomerID)
		if err != nil {
			failed = true
		} else if list != nil {
			invoices = list
		}
	}
	return inertia.Render("admin/billing/Invoices", inertia.Props{
		"invoices":    invoices,
		"load_failed": failed,
	})
}
