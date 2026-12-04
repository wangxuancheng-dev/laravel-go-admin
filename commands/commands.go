package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&CreateAdmin{},
	&MakeModule{},
	&MigrateTenants{},
	&UpgradeCheck{},
	&WorkflowDemo{},
}
