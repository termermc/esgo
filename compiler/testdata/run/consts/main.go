package main

import "time"

type Color int

const (
	Red Color = iota
	Green
	Blue
)

func (c Color) String() string { return [...]string{"red", "green", "blue"}[c] }

const (
	KB = 1 << (10 * (iota + 1))
	MB
)

const Pi = 3.14159
const Big = 1 << 40
const Name = "const"

const Timeout = 2 * time.Second

func main() {
	println(Red.String(), Green.String(), Blue.String(), int(Blue))
	println(KB, MB, Big, Name+"!")
	println(Pi > 3, 7/2, -7/2, 7%3, -7%3)
	const local = 10
	x := local
	println(x/4, x*local)
	f := 7.0
	println(int(f/2), int(-f/2))
	c := Blue
	c--
	println(c == Green, c.String())
	println(int(Timeout/time.Millisecond), 'a', "\x41")
	switch c {
	case Red:
		println("r")
	case Green:
		println("g")
	}
	println(1e3 == 1000.0, 0x1F, 0b11, 1_000)
	const half = 0.5
	y := 3
	println(float64(y)*half == 1.5)
}
