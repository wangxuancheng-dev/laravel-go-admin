package models

import (
	"strconv"
	"time"
)

// Department is a node in the organization tree. Users belong to at most one;
// roles' data scopes decide whose records a user sees through it.
type Department struct {
	ID       int64  `json:"id"`
	ParentID *int64 `json:"parent_id"`
	Name     string `json:"name"`
	// Path is the ids from the root down to this department, such as "/1/4/".
	Path       string    `json:"path"`
	Position   int       `json:"position"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	UsersCount *int      `json:"users_count,omitzero" model:"count"`
	Users      []User    `json:"-" model:"has_many,scope=Active"`
}

// ChildPath is the path of a department directly under d with the given id.
func (d Department) ChildPath(id int64) string {
	return d.Path + strconv.FormatInt(id, 10) + "/"
}

// Data scopes, from the narrowest: whose records a role lets its users see.
const (
	DataScopeSelf           = "self"
	DataScopeDepartment     = "department"
	DataScopeDepartmentTree = "department_tree"
	DataScopeAll            = "all"
)

// DataScopes lists every data scope, narrowest first.
var DataScopes = []string{DataScopeSelf, DataScopeDepartment, DataScopeDepartmentTree, DataScopeAll}

// DataScopeRank orders scopes by how much they show; an unknown scope ranks lowest.
func DataScopeRank(scope string) int {
	for i, s := range DataScopes {
		if s == scope {
			return i
		}
	}
	return -1
}
