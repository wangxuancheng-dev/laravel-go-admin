package apiscope

import (
	"slices"
	"strings"
)

// Catalog maps public API scopes to internal permission slugs.
// Clients request scopes; handlers still authorize with permission middleware.
var Catalog = map[string][]string{
	"articles:read":     {"articles.view"},
	"articles:write":    {"articles.view", "articles.create", "articles.update", "articles.delete", "articles.manage"},
	"users:read":        {"users.view"},
	"users:write":       {"users.view", "users.manage"},
	"roles:read":        {"roles.view"},
	"logs:read":         {"logs.view"},
	"security:read":     {"security.view"},
	"tasks:read":        {"tasks.view"},
	"media:read":        {"media.view"},
	"media:write":       {"media.view", "media.manage"},
	"tasks:write":       {"tasks.view", "tasks.create", "tasks.update", "tasks.delete"},
	"usage:read":        {"usage.view"},
	"settings:read":     {"settings.view"},
	"settings:write":    {"settings.view", "settings.manage"},
	"dictionaries:read": {"dictionaries.view"},
	"webhooks:manage":   {"webhooks.manage"},
}

// All lists public scope names (excluding "*").
func All() []string {
	out := make([]string, 0, len(Catalog))
	for name := range Catalog {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// Valid reports whether every scope in a comma-separated list is "*" or in the Catalog.
func Valid(scopes string) bool {
	for _, p := range split(scopes) {
		if _, ok := Catalog[p]; !ok && p != "*" {
			return false
		}
	}
	return true
}

// Normalize rewrites a comma-separated scope list without duplicates; empty
// or any "*" becomes "*". Check it with Valid first.
func Normalize(scopes string) string {
	parts := split(scopes)
	if len(parts) == 0 {
		return "*"
	}
	var out []string
	seen := map[string]bool{}
	for _, p := range parts {
		if p == "*" {
			return "*"
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	if len(out) == 0 {
		return "*"
	}
	return strings.Join(out, ",")
}

// Allows reports whether the given API scopes authorize permission slug.
func Allows(scopes []string, permission string) bool {
	if len(scopes) == 0 || slices.Contains(scopes, "*") {
		return true
	}
	for _, scope := range scopes {
		if slices.Contains(Catalog[scope], permission) {
			return true
		}
	}
	return false
}

// Permissions expands scopes to the set of permission slugs they grant.
func Permissions(scopes []string) []string {
	if len(scopes) == 0 || slices.Contains(scopes, "*") {
		return nil // unrestricted by scope layer
	}
	seen := map[string]bool{}
	var out []string
	for _, scope := range scopes {
		for _, p := range Catalog[scope] {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
		if _, ok := Catalog[scope]; !ok && scope != "" {
			if !seen[scope] {
				seen[scope] = true
				out = append(out, scope)
			}
		}
	}
	return out
}

func split(scopes string) []string {
	var out []string
	for _, part := range strings.Split(scopes, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
