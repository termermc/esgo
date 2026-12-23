// Command trace panics, to test stack traces.
package main

import "pkg.termer.net/esgo/compiler/testdata/trace/deep"

type job struct{ class int }

func (j job) run(new string) {
	deep.Each([]string{new, "é𝒳"}, func(s string) {
		j.step(s)
	})
}

func (j job) step(s string) {
	if s != "" {
		if deep.Twice(j.class) == 4 {
			deep.Fail(s, deep.Twice(1))
		}
	}
}

func main() {
	j := job{class: 2}
	j.run("x")
}
