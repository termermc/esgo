package greet

import "pkg.termer.net/esgo/examples/discrete/packages/fr/words"

var suffix = mark()

func mark() string { return "~" }

func init() { count = 100 }

func Bonjour(name string) string {
	count++
	return words.Hello + ", " + name + ending
}
