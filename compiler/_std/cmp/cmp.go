// Package cmp is esgo's version of the standard library package.
package cmp

type Ordered interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr |
		~float32 | ~float64 |
		~string
}

func Compare[T Ordered](x, y T) int {
	if x < y {
		return -1
	}
	if x > y {
		return 1
	}
	if x == y || x != x && y != y {
		return 0
	}
	// One is NaN, which comes before other numbers.
	if x != x {
		return -1
	}
	return 1
}

func Less[T Ordered](x, y T) bool { return x < y || x != x && y == y }

// Or is an operator instead where that is the same.
func Or[T comparable](vals ...T) T {
	var zero T
	for _, v := range vals {
		if v != zero {
			return v
		}
	}
	return zero
}
