package compiler

import (
	"strings"
	"testing"
)

// TestEmbed checks that a change to an embedded file is noticed.
func TestEmbed(t *testing.T) {
	dir, write := dynamicProgram(t, map[string]string{
		"main.go": "package main\n\nimport _ \"embed\"\n\n//go:embed a.txt\nvar a string\n\nfunc main() { println(a) }\n",
		"a.txt":   "first",
	})
	c := New(Config{Dir: dir})
	for _, want := range []string{"first", "second", "third"} {
		write("a.txt", want)
		res, err := c.Compile(".")
		if err != nil {
			t.Fatal(err)
		}
		if code := fileOf(t, res, "main.js").Code; !strings.Contains(code, `"`+want+`"`) {
			t.Errorf("no %q in\n%s", want, code)
		}
	}
	write("main.go", "package main\n\nimport _ \"embed\"\n\n//go:embed b.txt\nvar a string\n\nfunc main() { println(a) }\n")
	if _, err := c.Compile("."); err == nil || !strings.Contains(err.Error(), "cannot read b.txt") {
		t.Errorf("got error %v", err)
	}
	write("b.txt", "now it exists")
	if _, err := c.Compile("."); err != nil {
		t.Error(err)
	}
	write("main.go", "package main\n\nimport _ \"embed\"\n\n//go:embed *.txt\nvar a string\n\nfunc main() { println(a) }\n")
	if _, err := c.Compile("."); err == nil || !strings.Contains(err.Error(), "go:embed with anything but a single file") {
		t.Errorf("got error %v", err)
	}
}
