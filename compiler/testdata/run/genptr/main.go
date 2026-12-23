// Command genptr tests pointers to type parameters.
package main

import "pkg.termer.net/esgo/compiler/testdata/run/genptr/lib"

type inner struct{ N int }

type user struct {
	Name string
	In   inner
}

func (u *user) rename(name string) { u.Name = name }
func (u *user) reset()             { *u = user{Name: "reset"} }

//js:ref
type shared struct{ N int }

type number int

func ptr[T any](v T) *T            { return &v }
func deref[T any](p *T) T          { return *p }
func set[T any](p *T, v T)         { *p = v }
func isNil[T any](p *T) bool       { return p == nil }
func newOf[T any]() *T             { return new(T) }
func forward[T any](v T) *T        { return ptr(v) }
func list[T any](v T) []*T         { return []*T{&v} }
func each[T any](p *T, f func(*T)) { f(p) }

func derefOr[T any](p *T, def T) T {
	if p != nil {
		return *p
	}
	return def
}

func update[T any](v T, f func(*T)) T {
	f(&v)
	return v
}

func assigned[T any](a, b T) *T {
	p := &a
	a = b
	return p
}

func zeroed[T any]() (*T, *T) {
	var v T
	p, q := &v, &v
	return p, q
}

func named[T any](v T) (p *T, out T) {
	p = &out
	defer func() { println("deferred", p != nil) }()
	return p, v
}

func result[T any](v T, f func(*T)) (out T) {
	defer func() { f(&out) }()
	out = v
	return out
}

func add[T ~int | ~float64](p *T, n T) { *p += n; *p++ }

type resetter[T any] interface {
	*T
	reset()
}

func made[T any, P resetter[T]]() P {
	p := P(new(T))
	p.reset()
	return p
}

type cell[T any] struct {
	item  T
	items []T
	last  *T
}

func (c *cell[T]) ptr() *T          { return &c.item }
func (c *cell[T]) at(i int) *T      { return &c.items[i] }
func (c *cell[T]) set(v T)          { c.item = v }
func (c *cell[T]) save(p *T)        { c.last = p }
func (c *cell[T]) saved() T         { return *c.last }
func (c *cell[T]) inFunc() *T       { return func() *T { return &c.item }() }
func (c *cell[T]) setAt(i int, v T) { c.items[i] = v }

func calls() int { println("called"); return 7 }

func makeUser() user { println("made"); return user{Name: "made"} }

func seen(u user, p *user) string {
	set(p, user{Name: "changed"})
	return u.Name
}

func main() {
	u := user{"ann", inner{1}}
	p := ptr(u)
	p.Name = "bob"
	p.In.N = 2
	println(u.Name, u.In.N, p.Name, p.In.N)
	p.rename("cat")
	println(deref(p).Name, (*p).Name)
	copied := deref(p)
	copied.Name = "dan"
	copied.In.N = 9
	println(p.Name, p.In.N)

	n := ptr(5)
	*n++
	println(*n, deref(n), *ptr("s"), *ptr(number(3)), **ptr(n))
	println(*ptr(calls()), ptr(makeUser()).Name, deref(ptr(makeUser())).Name)

	next := user{"eve", inner{3}}
	old := p
	set(p, next)
	next.In.N = 10
	println(old.Name, old.In.N, p == old)
	set(n, 8)
	println(*n)

	println(isNil[user](nil), isNil(p), isNil[int](nil), isNil(n))
	println(newOf[user]().Name == "", *newOf[int](), newOf[[2]int]()[1])
	f := forward(u)
	f.Name = "frank"
	println(u.Name, f.Name, *forward(1.5))
	println(list(u)[0].Name, *list(4)[0])
	each(f, func(p *user) { p.Name = "each" })
	each(n, func(p *int) { *p = 11 })
	println(f.Name, *n)
	println(derefOr(nil, u).Name, derefOr(f, u).Name, derefOr(nil, 3), derefOr(n, 3))

	println(update(u, func(p *user) { p.Name = "updated" }).Name, u.Name, update(1, func(p *int) { *p = 2 }))
	a := assigned(u, *f)
	a.Name += "!"
	println(a.Name, f.Name, *assigned(1, 2))
	z1, z2 := zeroed[user]()
	z1.Name = "z"
	println(z2.Name, z1 == z2)
	i1, i2 := zeroed[int]()
	*i1 = 4
	println(*i2)
	np, nv := named(u)
	println(np.Name, nv.Name)
	ip, iv := named(6)
	println(*ip, iv)
	println(result(u, func(p *user) { p.Name = "late" }).Name, result(1, func(p *int) { *p = 5 }), u.Name)
	x, y := 1, 2.5
	add(&x, 2)
	add(&y, 2)
	println(x, y)
	println(made[user]().Name)

	arr := ptr([2]int{1, 2})
	arr[0] = 5
	set(arr, [2]int{arr[1], 6})
	println(arr[0], arr[1])
	direct := [2]int{1, 2}
	dp := &direct
	*dp = [2]int{3, 4}
	println(direct[0], dp[1])
	direct = [2]int{5, 6}
	println(dp[0])

	s := &shared{1}
	sp := ptr(*s)
	sp.N = 3
	println(sp.N)

	c := cell[user]{item: u, items: []user{u, *f}}
	cp, ca, cf := c.ptr(), c.at(1), c.inFunc()
	c.set(user{Name: "set"})
	println(cp.Name, cf.Name, c.item.Name)
	c.item = user{Name: "outside"}
	println(cp.Name)
	c.setAt(1, user{Name: "elem"})
	ca.In.N = 12
	println(ca.Name, c.items[1].In.N)
	c.items[1] = user{Name: "again"}
	println(ca.Name)
	c.save(&u)
	u.Name = "ann 2"
	println(c.saved().Name, c.last.Name)
	ci := cell[int]{items: []int{1, 2}}
	pi := ci.at(1)
	ci.setAt(1, 5)
	*pi++
	*ci.ptr() = 3
	ci.save(pi)
	println(ci.items[1], ci.item, ci.saved(), *ci.last)

	make := ptr[int]
	println(*make(9))
	println(seen(u, &u))
	v := user{Name: "v"}
	func(w user, q *user) { set(q, user{Name: "w"}); println(w.Name, q.Name) }(v, &v)

	items := []lib.Item{{1}, {2}}
	first, second := lib.At(items, 0), lib.Find(items, 1)
	items[0] = lib.Item{N: 5}
	items[1] = lib.Item{N: 6}
	println(first.N, second.N)
}
