// Command errorsas tests errors.As with targets of every kind.
package main

import "errors"

type notFound struct{ name string }

func (e *notFound) Error() string { return e.name }

type code int

func (c code) Error() string { return "code" }

type plain struct{ n int }

func (p plain) Error() string { return "plain" }

type list []error

func (l list) Error() string { return "list" }

type slow struct{ wait int }

func (s *slow) Error() string { return "slow" }
func (s *slow) Timeout() bool { return s.wait > 1 }

type timeout interface {
	error
	Timeout() bool
}

type wrap struct{ err error }

func (w *wrap) Error() string { return "wrap" }
func (w *wrap) Unwrap() error { return w.err }

type result struct {
	missing *notFound
	list    [2]*notFound
}

func (r *result) read(err error) bool { return errors.As(err, &r.missing) }

func find(err error, target **notFound) bool { return errors.As(err, target) }

func set(p *plain, err error) bool { return errors.As(err, p) }

func generic[T error](err error) (T, bool) {
	var t T
	ok := errors.As(err, &t)
	return t, ok
}

func name(err error) string {
	var nf *notFound
	switch {
	case errors.As(err, &nf):
		return nf.name
	case err == nil:
		return "nil"
	}
	return "other"
}

func main() {
	nf := &notFound{"file"}
	all := errors.Join(errors.New("first"), &wrap{nf}, code(5), plain{6}, list{nf}, &wrap{&slow{2}}, &notFound{"later"})
	println(name(nf), name(&wrap{nf}), name(all), name(nil), name(code(1)))

	var e *notFound
	if errors.As(all, &e) && e == nf {
		println("same")
	}
	before := e
	println(errors.As(code(1), &e), e == before)

	var c code
	println(errors.As(all, &c), int(c), errors.As(nf, &c))
	var p plain
	println(errors.As(all, &p), p.n)
	original := plain{1}
	println(errors.As(&wrap{original}, &p), p.n)
	p.n = 9
	println(original.n)
	q := &p
	println(set(q, all), p.n, q.n)

	var l list
	println(errors.As(all, &l), len(l))
	var t timeout
	println(errors.As(all, &t), t.Timeout())
	var any1 interface{ Missing() }
	println(errors.As(all, &any1), any1 == nil)

	// The same with AsType.
	c2, ok := errors.AsType[code](all)
	println(int(c2), ok)
	c2, ok = errors.AsType[code](nf)
	println(int(c2), ok)
	p2, ok := errors.AsType[plain](&wrap{original})
	p2.n = 20
	println(p2.n, original.n, ok)
	p2, ok = errors.AsType[plain](nil)
	println(p2.n, ok)
	l2, ok := errors.AsType[list](all)
	println(len(l2), ok)
	if t, ok := errors.AsType[timeout](all); ok {
		println(t.Timeout(), t.Error())
	}
	_, ok = errors.AsType[interface {
		error
		Missing()
	}](all)
	println(ok)
	_, ok = errors.AsType[*slow](all)
	println(ok)

	r := &result{}
	println(r.read(all), r.missing.name)
	i := 1
	println(errors.As(all, &r.list[i]), r.list[0] == nil, r.list[1].name)
	var found *notFound
	println(find(all, &found), found.name)
	g, ok := generic[*notFound](all)
	println(ok, g.name)

	// Each iteration has its own target.
	var names []func() string
	for _, err := range []error{&notFound{"x"}, &notFound{"y"}} {
		var e *notFound
		if errors.As(err, &e) {
			names = append(names, func() string { return e.name })
		}
	}
	println(names[0](), names[1]())
}
