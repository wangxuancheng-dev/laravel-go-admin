package apiscope

import (
	"slices"
	"strings"

	"app/internal/module"
)

// catalog maps the public API scopes the modules declare to the permission
// slugs they grant. Clients request scopes; handlers still authorize with
// permission middleware.
func catalog() map[string][]string {
	out := map[string][]string{}
	for _, scope := range module.APIScopes() {
		out[scope.Name] = scope.Permissions
	}
	return out
}

// All lists public scope names (excluding "*").
func All() []string {
	out := []string{}
	for name := range catalog() {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// Valid reports whether every scope in a comma-separated list is "*" or a scope a module declares.
func Valid(scopes string) bool {
	known := catalog()
	for _, p := range split(scopes) {
		if _, ok := known[p]; !ok && p != "*" {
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
	known := catalog()
	for _, scope := range scopes {
		if slices.Contains(known[scope], permission) {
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
	known := catalog()
	seen := map[string]bool{}
	var out []string
	for _, scope := range scopes {
		for _, p := range known[scope] {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
		if _, ok := known[scope]; !ok && scope != "" {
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
