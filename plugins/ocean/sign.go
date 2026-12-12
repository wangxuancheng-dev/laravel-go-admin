package ocean

import (
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// SignSortedMD5 builds the Ocean MD5 signature: drop sign and empty values,
// sort keys, join as k=v&, append secret=…, MD5 lowercase.
func SignSortedMD5(params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "sign" || v == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(params[k])
		b.WriteByte('&')
	}
	b.WriteString("secret=")
	b.WriteString(secret)
	sum := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// VerifySortedMD5 reports whether sign matches SignSortedMD5.
func VerifySortedMD5(params map[string]string, secret, sign string) bool {
	if sign == "" || secret == "" {
		return false
	}
	expected := SignSortedMD5(params, secret)
	return subtle.ConstantTimeCompare([]byte(expected), []byte(strings.ToLower(sign))) == 1
}

// FormValues copies a form map to string values (first value only).
func FormValues(form map[string][]string) map[string]string {
	out := make(map[string]string, len(form))
	for k, vs := range form {
		if len(vs) > 0 {
			out[k] = vs[0]
		}
	}
	return out
}

// RequireKeys returns an error naming the first missing key.
func RequireKeys(params map[string]string, keys ...string) error {
	for _, k := range keys {
		if strings.TrimSpace(params[k]) == "" {
			return fmt.Errorf("ocean: missing %s", k)
		}
	}
	return nil
}
