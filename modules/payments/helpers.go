package payments

import (
	"strconv"

	"go.laravel.com/web"

	"app/internal/tenancy"
)

func tenancyPath(r *web.Request, path string) string {
	return tenancy.Path(r, path)
}

func formatInt64(id int64) string {
	return strconv.FormatInt(id, 10)
}
