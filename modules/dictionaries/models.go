package dictionaries

import "time"

type Dictionary struct {
	ID          int64            `json:"id"`
	Code        string           `json:"code"`
	Name        string           `json:"name"`
	Description *string          `json:"description"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
	Items       []DictionaryItem `json:"items,omitzero" model:"has_many"`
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
	Dictionary   *Dictionary `json:"dictionary,omitzero" model:"belongs_to"`
}
