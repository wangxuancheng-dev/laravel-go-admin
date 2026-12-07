// Package oss wires plugins/oss into the app: the Alibaba Cloud OSS storage
// disk "oss", added when ALIYUN_OSS_* is set.
package oss

import (
	"app/internal/module"
	ossplugin "plugins/oss"
)

var Module = module.Module{
	Name:      "oss",
	Configure: ossplugin.Configure,
}
