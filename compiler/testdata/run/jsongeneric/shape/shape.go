// Package shape has generic structs for another package.
package shape

// Slot holds a value.
type Slot[T any] struct {
	Value T  `json:"value"`
	Last  *T `json:"last"`
}

// Edge refers to a Vertex, which refers back.
type Edge[W, T any] struct {
	Weight W             `json:"weight"`
	To     *Vertex[W, T] `json:"to"`
}

// Vertex has edges. It only needs W for them.
type Vertex[W, T any] struct {
	Data  T            `json:"data"`
	Edges []Edge[W, T] `json:"edges"`
}
