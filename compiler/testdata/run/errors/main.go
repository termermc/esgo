package main

import (
	"errors"
	"strconv"
)

type Code struct {
	N     int
	Cause error
}

func (c *Code) Error() string { return "code " + strconv.Itoa(c.N) }
func (c *Code) Unwrap() error { return c.Cause }

type Text string

func (t Text) Error() string { return "text " + string(t) }

type Val struct{ N int }

func (v Val) Error() string { return "val" }

var ErrBase = errors.New("base")

func run(n int) error {
	switch n {
	case 0:
		return nil
	case 1:
		return ErrBase
	case 2:
		return &Code{2, ErrBase}
	case 3:
		return Text("boo")
	}
	return Val{n}
}

func describe(err error) string {
	switch e := err.(type) {
	case nil:
		return "nil"
	case *Code:
		return "code:" + strconv.Itoa(e.N)
	case Text:
		return "text:" + string(e)
	case Val:
		return "val:" + strconv.Itoa(e.N)
	default:
		return "other:" + e.Error()
	}
}

func main() {
	for i := range 5 {
		err := run(i)
		println(describe(err), err == nil, errors.Is(err, ErrBase))
		if c, ok := errors.AsType[*Code](err); ok {
			println("is code", c.N)
		}
		if t, ok := err.(Text); ok {
			println("is text", string(t))
		}
	}
	println(run(3) == Text("boo"), run(3) == Text("x"), errors.Is(run(3), Text("boo")))
	err := errors.Unwrap(run(2))
	println(err == ErrBase, errors.Unwrap(err) == nil)
}
