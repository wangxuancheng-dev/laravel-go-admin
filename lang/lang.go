// Package lang holds the server's translations: one flat JSON file per
// locale, named by its code (zh.json, vi.json, zh-TW.json). en.json is the
// source text and the list of keys; other files may leave keys out, which
// then fall back to English. Keys starting with "field." translate the field
// words inside framework validation sentences ("field.amount": "金额").
package lang

import "embed"

//go:embed *.json
var Files embed.FS
