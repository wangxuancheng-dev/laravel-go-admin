package payagg

import laravel "go.laravel.com"

// Package installs nothing on the framework: drivers are called from the app
// module through PaymentProviders.
type Package struct{}

func New() *Package { return &Package{} }

func (p *Package) Register(app *laravel.Registrar) error { return nil }
