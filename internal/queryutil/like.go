package queryutil

import "strings"

// EscapeLike escapes \, %, and _ so user search terms stay literal in LIKE patterns.
func EscapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}
