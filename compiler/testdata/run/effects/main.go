// Struct parameters must be copied if a function that is called could change
// them, however indirectly.
package main

import (
	"slices"
	"strings"
)

type In struct{ N int }

type P struct {
	X  int
	In In
}

type Outer struct{ P P }

type Box[T any] struct{ V T }

type HoldsBox struct{ B Box[int] }

var (
	global  = P{X: 1}
	outer   Outer
	boxed   HoldsBox
	handler = func() { global.X = 9 }
	stored  func()
)

func deep1() { deep2(3) }
func deep2(n int) {
	if n > 0 {
		deep3(n - 1)
	}
}
func deep3(n int) {
	global.X += 10
	deep2(n)
}

func viaStatic(p P) int            { deep1(); return p.X }
func viaVar(p P) int               { handler(); return p.X }
func viaStored(p P) int            { stored(); return p.X }
func viaOuter(p P) int             { setOuter(); return p.X }
func setOuter()                    { o := &outer; *o = Outer{P{7, In{7}}} }
func viaIn(p P) int                { setIn(&global.In); return p.In.N }
func setIn(i *In)                  { i.N = 70 }
func viaInt(p P) int               { setInt(&global.In.N); return p.In.N }
func setInt(n *int)                { *n++ }
func viaBox(h HoldsBox) int        { setBox(&boxed.B, 5); return h.B.V }
func setBox[T any](b *Box[T], v T) { b.V = v }
func viaAny(p P) int               { set(&global.X, 33); return p.X }
func set[T any](p *T, v T)         { *p = v }

func call(f func())            { f() }
func callLater(f func())       { call(f) }
func viaArg(p P, f func()) int { callLater(f); return p.X }
func viaLit(p P) int           { callLater(func() { global.X = 44 }); return p.X }
func viaNamed(p P) int         { callLater(deep1); return p.X }
func viaLocal(p P) int {
	change := func() { global.X = 45 }
	callLater(change)
	return p.X
}
func viaNow(p P) int { func() { global.X = 46 }(); return p.X }
func viaDefer(p P) (n int) {
	later()
	return p.X
}
func later() { defer func() { global.X = 47 }() }

func viaSlices(p P) int {
	_ = slices.IndexFunc([]int{1}, func(int) bool { global.X = 48; return true })
	return p.X
}

type item interface{ apply(p *P) }
type reads struct{}
type writes struct{}

func (reads) apply(p *P)  {}
func (writes) apply(p *P) { p.X = 49 }

func viaHidden(p P, i item) int { i.apply(&global); return p.X }

type Applier interface{ Apply() }

func (writes) Apply() { global.X = 51 }

func viaInterface(p P, a Applier) int    { a.Apply(); return p.X }
func viaGeneric[A Applier](p P, a A) int { a.Apply(); return p.X }

func (p *P) Set(x int)        { p.X = x }
func viaMethod(p P, q *P) int { q.Set(52); return p.X }
func viaExpr(p P, q *P) int   { (*P).Set(q, 53); return p.X }
func viaValue(p P, q *P) int  { f := q.Set; f(54); return p.X }

type embeds struct{ *P }

func viaEmbedded(p P, e embeds) int { setEmbedded(e); return p.X }
func setEmbedded(e embeds)          { e.X = 55 }
func viaElem(p P, l []P) int        { setElem(l); return p.X }
func setElem(l []P)                 { l[0].X = 56 }

// Nothing here can change a P.
func label(s string) string { return strings.ToUpper(s) }
func harmless(p P) int {
	n := len(label("abc"))
	b := &Box[string]{}
	b.V = "x"
	call(func() { n++ })
	return p.X + n
}

func main() {
	stored = deep1
	reset := func() { global = P{X: 1, In: In{1}} }
	run := func(name string, f func(p P) int) {
		reset()
		println(name, f(global))
	}
	run("static", viaStatic)
	run("var", viaVar)
	run("stored", viaStored)
	run("in", viaIn)
	run("int", viaInt)
	run("any", viaAny)
	run("lit", viaLit)
	run("named", viaNamed)
	run("local", viaLocal)
	run("now", viaNow)
	run("defer", viaDefer)
	run("slices", viaSlices)
	run("harmless", harmless)
	reset()
	println("static", viaStatic(global))
	reset()
	println("arg", viaArg(global, func() { global.X = 2 }))
	reset()
	println("hidden", viaHidden(global, writes{}), viaHidden(global, reads{}))
	reset()
	println("interface", viaInterface(global, writes{}))
	reset()
	println("generic", viaGeneric(global, writes{}))
	reset()
	println("method", viaMethod(global, &global))
	reset()
	println("expr", viaExpr(global, &global))
	reset()
	println("value", viaValue(global, &global))
	reset()
	println("embedded", viaEmbedded(global, embeds{&global}))
	outer = Outer{P{1, In{1}}}
	println("outer", viaOuter(outer.P))
	println("box", viaBox(boxed))
	list := []P{{X: 1}}
	println("elem", viaElem(list[0], list))
}
