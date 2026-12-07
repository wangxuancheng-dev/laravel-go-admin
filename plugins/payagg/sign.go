// Package payagg is a portable payment driver kit: shared signing helpers and
// a Driver registry. Channel packages (e.g. ocean) register themselves; host
// apps adapt drivers to their own HTTP and ledger.
package payagg

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// SignJustPay builds the JustPay / Ocean MD5 signature: drop sign and empty
// values, sort keys, join as k=v&, append secret=…, MD5 lowercase.
func SignJustPay(params map[string]string, secret string) string {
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

// VerifyJustPay reports whether sign matches the JustPay rules.
func VerifyJustPay(params map[string]string, secret, sign string) bool {
	if sign == "" || secret == "" {
		return false
	}
	expected := SignJustPay(params, secret)
	return strings.EqualFold(expected, sign)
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
			return fmt.Errorf("payagg: missing %s", k)
		}
	}
	return nil
}
