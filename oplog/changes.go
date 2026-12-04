package oplog

import (
	"encoding/json"

	"go.laravel.com/web"
)

const changesSessionKey = "_oplog_changes"

// SetChanges stores a before/after map for the current request's operation log row.
// Sensitive keys are redacted before storage.
func SetChanges(r *web.Request, before, after map[string]any) {
	keys := redactKeys(r)
	payload, err := json.Marshal(map[string]any{
		"before": RedactMap(before, keys),
		"after":  RedactMap(after, keys),
	})
	if err != nil {
		return
	}
	r.Session().Put(changesSessionKey, string(payload))
}

func changesFrom(r *web.Request) *string {
	payload := map[string]any{}

	if v, _ := r.Session().Get(changesSessionKey).(string); v != "" {
		_ = json.Unmarshal([]byte(v), &payload)
		r.Session().Forget(changesSessionKey)
	}
	if input := stashedInput(r); len(input) > 0 {
		// Already redacted and size-capped in stashInput.
		payload["input"] = input
	}
	if len(payload) == 0 {
		return nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil
	}
	s := string(raw)
	return &s
}
