package ocean_test

import (
	"app/internal/module"
	"app/modules/ocean"
)

// bootstrap doesn't install the module, see its package comment.
func init() { module.Register(ocean.Module) }
