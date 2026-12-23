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

// Await waits for p and returns its failure as an error.
func Await[T any](p Promise[T]) (T, error) {
	<-p.done
	return *p.value, *p.err
}

// MustAwait is like Await, but panics if p failed. In JavaScript: await p.
func MustAwait[T any](p Promise[T]) T {
	v, err := Await(p)
	if err != nil {
		panic(err)
	}
	return v
}

// Push appends to s in place. In JavaScript: s.push(items).
func Push[T any](s *[]T, items ...T) {
	*s = append(*s, items...)
}

// Dyn loads the packages that f uses from imports marked //js:dynamic, and then
// calls f. It returns an error if they could not be loaded, and then f was not
// called. f must be a function literal. In JavaScript, packages are loaded with
// import(). In native Go they are part of the program, so this only calls f.
func Dyn(f func()) error {
	f()
	return nil
}

// MustDyn is like Dyn, but panics if the packages could not be loaded.
func MustDyn(f func()) { f() }
