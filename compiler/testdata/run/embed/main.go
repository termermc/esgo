package main

type Base struct{ ID int }

func (b *Base) SetID(n int) { b.ID = n }
func (b Base) GetID() int   { return b.ID }

type Mid struct {
	Base
	Name string
}

type Top struct {
	*Mid
	Extra int
}

type IDer interface{ GetID() int }

type Wrapper struct{ IDer }

func main() {
	m := Mid{Base{1}, "mid"}
	m.SetID(5)
	println(m.ID, m.GetID(), m.Base.ID)
	t := Top{Mid: &m, Extra: 1}
	t.SetID(9)
	println(m.ID, t.GetID(), t.Name)
	var i IDer = &m
	println(i.GetID())
	i = t
	println(i.GetID())
	i = m
	m.SetID(1)
	println(i.GetID())
	w := Wrapper{t}
	println(w.GetID())
	i = w
	println(i.GetID())
	c := m
	c.SetID(100)
	println(m.ID, c.ID)
}
