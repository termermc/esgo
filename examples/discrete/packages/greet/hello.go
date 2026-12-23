package greet

import "pkg.termer.net/esgo/examples/discrete/packages/en/words"

// Depends on suffix, which is declared in a later file.
var ending = suffix + "!"

var count int

func Hello(name string) string {
	count++
	return words.Hello + ", " + name + ending
}

func Count() int { return count }
