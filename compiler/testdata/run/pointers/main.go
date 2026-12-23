package main

type Node struct {
	Val  int
	Next *Node
}

type Counter struct {
	N    int
	Hits []int
}

func (c *Counter) Inc() *Counter { c.N++; return c }

func set(p *int, v int) { *p = v }
func grow(s *[]int)     { *s = append(*s, 1) }
func rename(s *string)  { *s += "!" }
func reset(c *Counter)  { *c = Counter{} }
func replace(p **Node)  { *p = &Node{Val: 42} }

func main() {
	x := 1
	p := &x
	*p = 5
	*p += 2
	println(x, *p)
	set(&x, 10)
	println(x)
	q := p
	println(p == q, *q)

	var s []int
	grow(&s)
	grow(&s)
	println(len(s))
	name := "bob"
	rename(&name)
	println(name)

	c := Counter{}
	c.Inc().Inc()
	println(c.N)
	set(&c.N, 33)
	println(c.N)
	c.Hits = []int{1, 2}
	hits := c.Hits
	set(&hits[1], 9)
	println(c.Hits[1])
	d := &c
	reset(&c)
	println(d.N, len(d.Hits))

	list := &Node{1, &Node{2, &Node{3, nil}}}
	total := 0
	for n := list; n != nil; n = n.Next {
		total += n.Val
	}
	println(total)
	replace(&list)
	println(list.Val, list.Next == nil)
	np := new(int)
	*np++
	println(*np)
	i := 0
	inc := func() { i++ }
	pi := &i
	inc()
	inc()
	println(*pi, i)
	arr := []Counter{{N: 1}, {N: 2}}
	e := &arr[1]
	e.N = 50
	println(arr[1].N)
	arr[1].Inc()
	println(e.N)
	arr[1] = Counter{N: 7}
	println(e.N)
}
