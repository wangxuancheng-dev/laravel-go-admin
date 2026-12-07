package payments

import (
	"encoding/json"
	"sort"
	"strings"
)

// DecodeParams reads a JSON object of string extras (empty → nil map).
func DecodeParams(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" {
		return map[string]string{}
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return map[string]string{}
	}
	return out
}

// EncodeParams stores extras as JSON object.
func EncodeParams(params map[string]string) string {
	if len(params) == 0 {
		return "{}"
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

// MergeParams overlays maps left-to-right (later wins).
func MergeParams(layers ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, layer := range layers {
		for k, v := range layer {
			if strings.TrimSpace(k) == "" {
				continue
			}
			out[k] = v
		}
	}
	return out
}

// ParamPairs is the form shape for dynamic key/value rows.
type ParamPair struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

func pairsToMap(pairs []ParamPair) map[string]string {
	out := map[string]string{}
	for _, p := range pairs {
		k := strings.TrimSpace(p.Key)
		if k == "" {
			continue
		}
		out[k] = p.Value
	}
	return out
}

func mapToPairs(m map[string]string) []ParamPair {
	if len(m) == 0 {
		return []ParamPair{}
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]ParamPair, 0, len(keys))
	for _, k := range keys {
		out = append(out, ParamPair{Key: k, Value: m[k]})
	}
	return out
}
