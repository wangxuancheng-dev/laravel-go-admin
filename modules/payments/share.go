package payments

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/tenancy"
)

func shareProps(r *web.Request) (inertia.Props, error) {
	if !tenancy.InConsole(r) {
		return nil, nil
	}
	return inertia.Props{"currencies": Currencies()}, nil
}
