package main

import "time"

type P struct{ X int }

func (p P) Show(s string)  { println(s, p.X) }
func (p *P) Ptr(s string)  { println(s, p.X) }
func (p P) Get() int       { return p.X }
func show(s string, n int) { println(s, n) }

type Node struct {
	Val  int
	Next *Node
}

func reverse(n *Node) *Node {
	var prev *Node
	for n != nil {
		n.Next, prev, n = prev, n, n.Next
	}
	return prev
}

func set(p *int, v int) { *p = v }

func defers() {
	x := 1
	p := P{1}
	defer show("arg", x)
	defer p.Show("value")
	defer p.Ptr("pointer")
	x = 2
	p.X = 2
	println("body", x)
}

func single() {
	x := 1
	defer show("single", x)
	x = 5
	println(x)
}

func loop() {
	for i := 0; i < 3; i++ {
		defer show("loop", i*2)
	}
}

func main() {
	defers()
	single()
	loop()

	list := &Node{1, &Node{2, &Node{3, nil}}}
	for n := reverse(list); n != nil; n = n.Next {
		println(n.Val)
	}

	s := []int{0, 0, 0}
	i := 0
	i, s[i] = 2, 7
	println(i, s[0], s[2])
	s[i], i = i, 1
	println(s[2], i)

	ps := []P{{1}, {2}}
	set(&ps[i].X, 40)
	println(ps[1].X)
	ptr := &s[i]
	i = 0
	*ptr = 9
	println(s[0], s[1])

	f := ps[1].Get
	ps[1].X = 41
	println(f(), ps[1].Get())
	g := P.Get
	println(g(ps[1]))
	println(P.Get(P{3}), (*P).Get(&P{4}))

	var k, v int
	for k, v = range []int{5, 6} {
	}
	println(k, v)
	for s[2] = range 4 {
	}
	println(s[2])

	x := 1
	go show("go", x)
	x = 2
	time.Sleep(time.Millisecond)
	println(x)
	a := [3]int{1, 2, 3}
	j := 0
	a[j], j = 5, 2
	println(a[0], j)
}
