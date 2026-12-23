// Package deep has functions that call back or fail.
package deep

//js:inline
func Twice(n int) int { return n * 2 }

// Each calls f for each item.
func Each(list []string, f func(s string)) {
	for _, s := range list {
		f(s)
	}
}

// Fail panics.
func Fail(why string, n int) {
	if n > 1 {
		panic("failed: " + why)
	}
}
