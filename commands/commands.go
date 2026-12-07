package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&CreateAdmin{},
	&MakeModule{},
	&MigrateTenants{},
	&OpenAPISDK{},
	&PluginInstall{},
	&PluginRemove{},
	&UpgradeCheck{},
	&WorkflowDemo{},
}
