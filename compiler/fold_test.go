package compiler

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"
)

// TestFold checks that unreachable code does not affect the rest: it does not make
// functions async, and what it uses is not in the output.
func TestFold(t *testing.T) {
	p := newProject(t)
	p.write("main.go", `package main

import (
	"os"
	"runtime"
	"time"
)

func slow() { time.Sleep(1); println("slow") }

func work() {
	println("before")
	if runtime.GOOS != "js" {
		slow()
	}
	println("after", runtime.GOARCH != "wasm" && os.Getpid() < 0)
	if runtime.GOARCH == "wasm" {
		return
	}
	println(os.Getenv("HOME"))
}

func main() { work() }
`)
	const want = `function work() {
  console.log("before")
  console.log("after", false)
  return
}

function main() { work() }

main()
`
	for _, dev := range []bool{false, true} {
		cfg := p.config(dev)
		cfg.SourceMaps = false
		res, err := Compile(cfg, ".")
		if err != nil {
			t.Fatal(err)
		}
		code := fileOf(t, res, "main.js").Code
		if !dev && code != want {
			t.Errorf("got\n%s", code)
		}
		if dev && (!strings.Contains(code, "\nfunction work()") || !strings.Contains(code, "async function slow()")) {
			t.Errorf("got\n%s", code)
		}
	}
}

// TestIncrementalFold changes a constant that decides which code of another package
// is removed. That code must come back.
func TestIncrementalFold(t *testing.T) {
	for _, dev := range []bool{false, true} {
		p := newProject(t)
		p.write("a/a.go", "package a\n\nconst On = false\n")
		p.write("b/b.go", "package b\n\nimport \"example.com/x/a\"\n\nfunc F(n int) int {\n\tx := n * 2\n\tif a.On {\n\t\treturn x\n\t}\n\treturn n\n}\n")
		p.write("main.go", "package main\n\nimport \"example.com/x/b\"\n\nfunc main() { println(b.F(1)) }\n")
		c := New(p.config(dev))
		for _, on := range []string{"false", "true", "false", "true"} {
			p.write("a/a.go", "package a\n\nconst On = "+on+"\n")
			res, err := p.same(c, dev, ".")
			if err != nil {
				t.Fatal(err)
			}
			code := fileOf(t, res, "b.js").Code
			if got := strings.Contains(code, "return x"); got != (on == "true") {
				t.Errorf("On = %s:\n%s", on, code)
			}
		}
	}
}

// BenchmarkFold measures removing code from a large file, which has little to remove.
func BenchmarkFold(b *testing.B) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "lower_stmt.go", nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		b.Fatal(err)
	}
	s := &source{info: newInfo()}
	conf := types.Config{Error: func(error) {}}
	conf.Check("x", fset, []*ast.File{f}, s.info)
	for b.Loop() {
		s.fold(f)
	}
}
