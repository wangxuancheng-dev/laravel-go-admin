// Package sentry wires plugins/sentry into the app: server errors and error
// log lines go to Sentry when SENTRY_DSN is set.
package sentry

import (
	laravel "go.laravel.com"

	"app/internal/module"
	sentryplugin "plugins/sentry"
)

var Module = module.Module{
	Name:     "sentry",
	Packages: func() []laravel.Package { return []laravel.Package{sentryplugin.New()} },
}
