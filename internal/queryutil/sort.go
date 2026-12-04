package queryutil

import (
	"slices"
	"strings"

	"go.laravel.com/model"
)

// Sort is a list's ordering as the query string asks for it.
type Sort struct {
	Column string
	Dir    string // "asc" or "desc"
}

// Newest is the usual default: most recently created first.
var Newest = Sort{Column: "id", Dir: "desc"}

// SortBy keeps the requested column when the list allows it and falls back to
// fallback otherwise, so a crafted query string can't order by arbitrary SQL.
func SortBy(column, dir string, fallback Sort, allowed ...string) Sort {
	if !slices.Contains(allowed, column) {
		return fallback
	}
	if strings.EqualFold(dir, "asc") {
		return Sort{Column: column, Dir: "asc"}
	}
	return Sort{Column: column, Dir: "desc"}
}

// ApplySort orders query by s, breaking ties by id so rows never move between pages.
func ApplySort[T any](query *model.Builder[T], s Sort) *model.Builder[T] {
	if s.Dir == "asc" {
		query = query.OrderBy(s.Column)
		if s.Column != "id" {
			query = query.OrderBy("id")
		}
		return query
	}
	query = query.OrderByDesc(s.Column)
	if s.Column != "id" {
		query = query.OrderByDesc("id")
	}
	return query
}
