// Package lib returns pointers into its arguments.
package lib

type Item struct{ N int }

func At(list []Item, i int) *Item    { return &list[i] }
func Find[T any](list []T, i int) *T { return &list[i] }
