package sms

import (
	"app/internal/module"
	"app/internal/tenancy"
	"go.laravel.com/web"
)

// settingsSectionFor merges alert numbers and (on the install console) the
// gateway into one settings.tsx render: ModuleSections keys by module name.
func settingsSectionFor(scope module.Scope) module.Section {
	return module.Section{
		Page:  "settings",
		Label: "SMS",
		Props: func(r *web.Request) (any, error) {
			out := map[string]any{}
			if alertsEnabled(r) {
				alerts, err := loadAlerts(r, scope)
				if err != nil {
					return nil, err
				}
				out["alerts"] = alerts
			}
			showGateway := scope == module.Platform || !tenancy.Enabled(r)
			if showGateway {
				props, err := gatewayProps(r)
				if err != nil {
					return nil, err
				}
				for k, v := range props.(map[string]any) {
					out[k] = v
				}
			}
			if len(out) == 0 {
				return nil, nil
			}
			return out, nil
		},
	}
}

var settingsSection = settingsSectionFor(module.Tenant)
var platformSettingsSection = settingsSectionFor(module.Platform)
