// Package lang holds the server's translations for go.laravel.com/lang: one
// JSON file per locale, named by its code (zh.json, vi.json, zh_TW.json),
// mapping the app's English text to its translation. The app is written in
// English, so there is no en.json; text a file leaves out shows in English.
// The files also hold the framework's own messages (laravel lang:publish
// <code>) and field labels keyed by their English word ("amount": "金额").
package lang

import "embed"

//go:embed *.json
var Files embed.FS
