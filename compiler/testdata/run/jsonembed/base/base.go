// Package base has structs that another package embeds.
package base

// Model is what every record has.
type Model struct {
	ID      int      `json:"id"`
	Tags    []string `json:"tags,omitempty"`
	version int
}

// Bump changes a field that JSON does not have.
func (m *Model) Bump() int { m.version++; return m.version }

// Page is generic.
type Page[T any] struct {
	Items []T `json:"items"`
	Next  *T  `json:"next"`
}
