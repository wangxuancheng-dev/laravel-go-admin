package oplog

import (
	"encoding/json"

	"go.laravel.com/web"
)

const changesSessionKey = "_oplog_changes"

// SetChanges stores a before/after map for the current request's operation log row.
func SetChanges(r *web.Request, before, after map[string]any) {
	payload, err := json.Marshal(map[string]any{"before": before, "after": after})
	if err != nil {
		return
	}
	r.Session().Put(changesSessionKey, string(payload))
}

func changesFrom(r *web.Request) *string {
	v, _ := r.Session().Get(changesSessionKey).(string)
	r.Session().Forget(changesSessionKey)
	if v == "" {
		return nil
	}
	return &v
}
