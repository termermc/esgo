// Command contextvalues tests context.WithValue.
package main

import (
	"context"
	"time"

	"pkg.termer.net/esgo/compiler/testdata/run/contextvalues/other"
)

type key struct{}

type number int

type text string

type generic[T any] struct{}

type pointer struct{ name string }

//js:typed
type user struct{ name string }

func (u *user) rename(s string) { u.name = s }

var (
	byPointer = &pointer{"a"}
	like      = &pointer{"a"}
	shared    key
)

type holder struct{ context.Context }

func show(name string, v any) {
	s, ok := v.(string)
	println(name, s, ok, v == nil)
}

func local1(ctx context.Context) context.Context {
	type mine struct{}
	return context.WithValue(ctx, mine{}, "local")
}

func local2(ctx context.Context) any {
	type mine struct{}
	return ctx.Value(mine{})
}

func at(ctx context.Context, i int) any { return ctx.Value(number(i)) }

func main() {
	root := context.Background()
	show("none", root.Value(key{}))
	ctx := context.WithValue(root, key{}, "main")
	ctx = other.With(ctx, "other")
	show("empty struct", ctx.Value(key{}))
	show("variable", ctx.Value(shared))
	a, b := other.Get(ctx)
	println(a, b)
	show("the same number of another type", ctx.Value(number(0)))

	ctx = context.WithValue(ctx, number(1), "one")
	ctx = context.WithValue(ctx, number(2), "two")
	for i := range 4 {
		show("number", at(ctx, i))
	}
	show("no type of its own", ctx.Value(1))
	ctx = context.WithValue(ctx, text("1"), "text")
	ctx = context.WithValue(ctx, "1", "string")
	ctx = context.WithValue(ctx, true, "bool")
	word := text("1")
	show("text", ctx.Value(word))
	show("string", ctx.Value("1"))
	show("bool", ctx.Value(len(a) > 0))
	show("still a number", ctx.Value(number(1)))

	ctx = context.WithValue(ctx, generic[int]{}, "of int")
	ctx = context.WithValue(ctx, generic[*user]{}, "of user")
	show("generic", ctx.Value(generic[int]{}))
	show("generic", ctx.Value(generic[*user]{}))
	show("generic", ctx.Value(generic[string]{}))

	ctx = context.WithValue(ctx, byPointer, "pointer")
	show("pointer", ctx.Value(byPointer))
	show("another pointer", ctx.Value(like))
	show("local", local2(local1(ctx)))

	inner := context.WithValue(ctx, key{}, "inner")
	show("inner", inner.Value(key{}))
	show("outer", ctx.Value(key{}))
	show("nil", context.WithValue(inner, key{}, nil).Value(key{}))
	u, ok := context.WithValue(ctx, key{}, &user{"Ann"}).Value(key{}).(*user)
	println(u.name, ok)
	show("embedded", holder{ctx}.Value(key{}))

	// Values and cancellation work together.
	c1, cancel := context.WithCancel(inner)
	c2 := context.WithValue(c1, number(9), "nine")
	c3, stop := context.WithTimeout(c2, time.Hour)
	defer stop()
	show("through a cancel", c3.Value(key{}))
	show("through a timeout", c3.Value(number(9)))
	println(c2.Err() == nil, c3.Err() == nil)
	cancel()
	<-c2.Done()
	<-c3.Done()
	println(c2.Err() == context.Canceled, c3.Err() == context.Canceled, inner.Err() == nil)
	late, stopLate := context.WithCancel(c2)
	defer stopLate()
	show("after it was canceled", late.Value(number(9)))
	println(late.Err() == context.Canceled)
}
