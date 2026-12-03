package tenancy

import (
	"context"
)

// Platform returns a context bound to the platform database: the database ctx
// used before Enter bound it to a tenant, including any transaction it was in.
func Platform(ctx context.Context) context.Context {
	if platform := From(ctx).platform; platform != nil {
		return platform.Context(ctx)
	}
	return ctx
}
