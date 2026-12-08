package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&CreateAdmin{},
	&MakeModule{},
	&MigrateTenants{},
	&TenantStatus{},
	&OpenAPISDK{},
	&PluginInstall{},
	&PluginRemove{},
	&PluginSign{},
	&PluginVerify{},
	&UpgradeCheck{},
	&BroadcastDemo{},
	&WorkflowDemo{},
}
