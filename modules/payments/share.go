package payments

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func shareProps(r *web.Request) (inertia.Props, error) {
	return inertia.Props{"currencies": Currencies()}, nil
}
