package dictionaries

import (
	"time"

	"go.laravel.com/model"
)

type Dictionary struct {
	ID          int64            `json:"id"`
	Code        string           `json:"code"`
	Name        string           `json:"name"`
	Description *string          `json:"description"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
	DeletedAt   *time.Time       `json:"deleted_at,omitempty"`
	Items       []DictionaryItem `json:"items,omitzero" model:"has_many,scope=Active"`
}

// Active keeps dictionaries that have not been soft-deleted.
func (Dictionary) Active(q *model.Builder[Dictionary]) *model.Builder[Dictionary] {
	return q.WhereNull("deleted_at")
}

type DictionaryItem struct {
	ID           int64       `json:"id"`
	DictionaryID int64       `json:"dictionary_id"`
	Label        string      `json:"label"`
	Value        string      `json:"value"`
	Sort         int64       `json:"sort"`
	Enabled      bool        `json:"enabled"`
	CreatedAt    time.Time   `json:"created_at"`
	UpdatedAt    time.Time   `json:"updated_at"`
	DeletedAt    *time.Time  `json:"deleted_at,omitempty"`
	Dictionary   *Dictionary `json:"dictionary,omitzero" model:"belongs_to"`
}

// Active keeps dictionary items that have not been soft-deleted.
func (DictionaryItem) Active(q *model.Builder[DictionaryItem]) *model.Builder[DictionaryItem] {
	return q.WhereNull("deleted_at")
}
