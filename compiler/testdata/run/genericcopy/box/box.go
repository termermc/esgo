// Package box has generic structs for another package.
package box

// Box holds a value.
type Box[T any] struct {
	V T
	N int
}

// Two holds boxes.
type Two[A, B any] struct {
	A Box[A]
	B [2]Box[B]
}

// Key can be compared.
type Key[T comparable] struct {
	In Box[T]
	S  string
}

// Point is a struct that needs a class.
//
//js:typed
type Point struct{ X, Y int }
