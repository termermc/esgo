// Package sync is esgo's version of the standard library package.
package sync

type Once struct{ done bool }

func (o *Once) Do(f func()) {
	if !o.done {
		o.done = true
		f()
	}
}

func OnceValue[T any](f func() T) func() T {
	done := false
	var value T
	return func() T {
		if !done {
			value = f()
			done = true
		}
		return value
	}
}

// Pool keeps every value, since JavaScript cannot tell when memory is low.
type Pool struct {
	New   func() any
	items []any
}

func (p *Pool) Get() any {
	if n := len(p.items); n > 0 {
		x := p.items[n-1]
		p.items = p.items[:n-1]
		return x
	}
	if p.New != nil {
		return p.New()
	}
	return nil
}

func (p *Pool) Put(x any) {
	if x != nil {
		p.items = append(p.items, x)
	}
}
