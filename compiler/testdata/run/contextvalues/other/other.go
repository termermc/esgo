// Package other has a key like that of the main package.
package other

import "context"

type key struct{}

type number int

func With(ctx context.Context, s string) context.Context {
	return context.WithValue(context.WithValue(ctx, key{}, s), number(0), s+" 0")
}

func Get(ctx context.Context) (string, string) {
	a, _ := ctx.Value(key{}).(string)
	b, _ := ctx.Value(number(0)).(string)
	return a, b
}
