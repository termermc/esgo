// Package meta has operations for esgo that Go has no direct equivalent for. In
// esgo output, calls become the matching JavaScript syntax. In native Go, they
// are ordinary functions, so shared code can use them.
package meta

import "fmt"

// Promise is a goroutine's future result natively, and a Promise in JavaScript.
type Promise[T any] struct {
	done  chan struct{}
	value *T
	err   *error
}

// Async starts f. In JavaScript: (async () => { ... })().
func Async[T any](f func() T) Promise[T] {
	p := Promise[T]{make(chan struct{}), new(T), new(error)}
	go func() {
		defer close(p.done)
		defer func() {
			if r := recover(); r != nil {
				if err, ok := r.(error); ok {
					*p.err = err
				} else {
					*p.err = fmt.Errorf("%v", r)
				}
			}
		}()
		*p.value = f()
	}()
	return p
}

// Await waits for p and panics if it failed. In JavaScript: await p.
func Await[T any](p Promise[T]) T {
	v, err := TryAwait(p)
	if err != nil {
		panic(err)
	}
	return v
}

// TryAwait waits for p and returns its failure as an error.
func TryAwait[T any](p Promise[T]) (T, error) {
	<-p.done
	return *p.value, *p.err
}

// Push appends to s in place. In JavaScript: s.push(items).
func Push[T any](s *[]T, items ...T) {
	*s = append(*s, items...)
}
