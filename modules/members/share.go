package members

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func shareProps(r *web.Request) (inertia.Props, error) {
	props := inertia.Props{
		"member_auth": map[string]any{"member": nil},
	}
	if m := Current(r); m != nil {
		props["member_auth"] = map[string]any{
			"member": map[string]any{
				"id": m.ID, "name": m.Name, "email": m.Email,
			},
		}
	}
	return props, nil
}
