package main

import "errors"

type wrap struct {
	text string
	err  error
}

func (e *wrap) Error() string { return e.text }
func (e *wrap) Unwrap() error { return e.err }

type many struct{ errs []error }

func (e *many) Error() string   { return "many" }
func (e *many) Unwrap() []error { return e.errs }

type like struct{ target error }

func (e *like) Error() string        { return "like" }
func (e *like) Is(target error) bool { return target == e.target }

type rare struct{ n int }

func (e *rare) Error() string { return "rare" }

func main() {
	a, b, c := errors.New("a"), errors.New("b"), errors.New("c")
	println(errors.Join() == nil, errors.Join(nil, nil) == nil)
	println(errors.Is(nil, nil), errors.Is(a, nil), errors.Is(nil, a), errors.Is(&wrap{"w", nil}, nil), errors.Is(errors.Join(a), nil))
	one := errors.Join(nil, a)
	println(one.Error(), one == a, errors.Unwrap(one) == nil)
	j := errors.Join(&wrap{"wrapped", a}, nil, errors.Join(b, &many{[]error{&like{c}, &wrap{"r", &rare{7}}}}))
	println(j.Error())
	println(errors.Is(j, a), errors.Is(j, b), errors.Is(j, c), errors.Is(j, errors.New("a")), errors.Is(j, j))
	println(errors.Is(&wrap{"outer", j}, b), errors.Unwrap(&wrap{"outer", j}) == j)
	r, ok := errors.AsType[*rare](&wrap{"outer", j})
	println(ok, r.n)
	_, ok = errors.AsType[*rare](errors.Join(a, b))
	println(ok)
	w, ok := errors.AsType[*wrap](j)
	println(ok, w.text)
}
