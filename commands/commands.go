package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&CreateAdmin{},
	&LoginExpire{},
	&MakeModule{},
	&MigrateTenants{},
	&TenantStatus{},
	&OpenAPISDK{},
	&PluginInstall{},
	&PluginRemove{},
	&PluginSign{},
	&PluginVerify{},
	&SettlePayout{},
	&UpgradeCheck{},
	&WorkflowDemo{},
}
