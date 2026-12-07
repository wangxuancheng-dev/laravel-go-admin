// Package cos wires plugins/cos into the app: the Tencent Cloud COS storage
// disk "cos", added when TENCENT_COS_* is set.
package cos

import (
	"app/internal/module"
	cosplugin "plugins/cos"
)

var Module = module.Module{
	Name:      "cos",
	Configure: cosplugin.Configure,
}
