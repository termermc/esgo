package compiler

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// variants holds different versions of each file of a program. Any combination
// can be compiled, though some have errors.
var variants = map[string][]string{
	"a/types.go": {
		"package a\n\ntype P struct{ X int }\n\ntype In struct{ N int }\n",
		"package a\n\n// Moved down, which changes positions but nothing else.\n\n\ntype P struct{ X int }\n\ntype In struct{ N int }\n",
		"package a\n\ntype P struct {\n\tX int\n\tY int\n}\n\ntype In struct{ N int }\n",
		"package a\n\n//js:ref\ntype P struct{ X int }\n\ntype In struct{ N int }\n",
		"package a\n\ntype P struct {\n\tX int\n\tin In\n}\n\ntype In struct{ N int }\n",
		"package a\n\ntype P struct {\n\tX int `json:\"ex\"`\n\tin In\n}\n\ntype In struct{ N, M int }\n",
		"package a\n\n//js:typed\ntype P struct{ X int }\n\ntype In struct{ N int }\n",
		"package a\n\ntype P struct {\n\tX int\n\tC chan int\n}\n\ntype In struct{ N int }\n", // cannot be decoded
		"package a\n\ntype P struct{ X int }\n\ntype In struct{ N int \n",                     // syntax error
	},
	"a/funcs.go": {
		"package a\n\nfunc Touch(p *P) int { return p.X }\n",
		"package a\n\nvar g P\n\nvar h In\n\nfunc Touch(p *P) int { g.X++; return p.X }\n",
		"package a\n\nvar g P\n\nvar h In\n\nfunc Touch(p *P) int { h.N++; return p.X }\n",
		"package a\n\nfunc Touch(p *P) int { p.X++; return p.X }\n",
		"package a\n\nfunc Touch(p *P) int { helper(p); return p.X }\n\nfunc helper(p *P) { p.X = 5 }\n",
		"package a\n\nvar c = make(chan int, 1)\n\nfunc Touch(p *P) int { c <- 1; return <-c }\n",
		// Pointers to elements change how importers assign to them.
		"package a\n\nfunc Touch(p *P) int { return p.X }\n\nfunc At(s []P, i int) *P { return &s[i] }\n",
		"package a\n\nfunc Touch(p *P) int { return p.X }\n\nfunc At(s []P, i int) *P { return nil }\n",
		"package a\n\nfunc Touch(p *P) string { return \"text\" }\n",
		"package a\n\nfunc Touch(p *P) int { return p.Z }\n",
		"package a\n\nfunc Touch(p *P) int { return p.X & 1 }\n",
		"package a\n\nimport \"strings\"\n\nfunc Touch(p *P) int { return len(strings.Repeat(\"a\", p.X)) }\n",
	},
	"a/more.go": {
		"package a\n\nconst Size = 1\n\n//js:inline\nfunc Double(n int) int { return n * 2 }\n\nfunc Last[T any](s []T) T { return s[len(s)-1] }\n\ntype Shower interface{ Show() int }\n\nfunc (p P) Show() int { return p.X }\n",
		// These differ from the first in one way that importers can notice.
		"package a\n\nconst Size = 1\n\n//js:inline\nfunc Double(n int) int { return n + n }\n\nfunc Last[T any](s []T) T { return s[len(s)-1] }\n\ntype Shower interface{ Show() int }\n\nfunc (p P) Show() int { return p.X }\n",
		"package a\n\nconst Size = 1\n\n//js:inline\nfunc Double(n int) int { return n * 2 }\n\nfunc Last[T any](s []T) T { return s[len(s)-1] }\n\ntype Shower interface {\n\t//js:readonly\n\tShow() int\n}\n\nfunc (p P) Show() int { return p.X }\n",
		"package a\n\nconst Size = 1\n\n//js:inline\nfunc Double(n int) int { return n * factor }\n\nvar factor = 2\n\nfunc Last[T any](s []T) T { return s[len(s)-1] }\n\ntype Shower interface{ Show() int }\n\nfunc (p P) Show() int { return p.X * factor }\n",
		"package a\n\nconst Size = 1\n\n//js:inline\nfunc Double(n int) int { return n * 2 }\n\nfunc Last[T any](s []T) T { return s[len(s)-1] }\n\ntype Shower interface{ Show() int }\n\nfunc (p P) Show() int { return <-ready }\n\nvar ready = make(chan int, 1)\n\nfunc init() { ready <- 1 }\n",
		"package a\n\nconst Size = 1\n\n//js:inline\nfunc Double(n int) int { return n * 2 }\n\nfunc Last[T any](s []T) T { return s[len(s)-1] }\n\ntype Shower interface{ Show() int }\n\nfunc (p P) Show() int { ready <- 1; return <-ready }\n\nvar ready = make(chan int, 1)\n\nfunc init() {}\n",
		"package a\n\nconst Size = 2\n\n//js:inline\nfunc Double(n int) int { return n + n }\n\nfunc Last[T any](s []T) T { return s[len(s)-1] }\n\ntype Shower interface{ Show() int }\n\nfunc (p P) Show() int { return p.X }\n",
		"package a\n\nconst Size = 1\n\nfunc Double(n int) int { return n * 2 }\n\nfunc Last[T any](s []T) T {\n\tvar zero T\n\tif len(s) == 0 {\n\t\treturn zero\n\t}\n\treturn s[len(s)-1]\n}\n\ntype Shower interface {\n\t//js:readonly\n\tShow() int\n}\n\nfunc (p P) Show() int { return p.X }\n",
		"package a\n\nconst Size = 1\n\n//js:inline\nfunc Double(n int) int { return n * factor }\n\nvar factor = 2\n\nfunc Last[T any](s []T) T { return s[len(s)-1] }\n\ntype Shower interface{ Show() int }\n\nfunc (p P) Show() int { return p.X }\n\nfunc (p P) Extra() int {\n\ttype P struct{ X string }\n\treturn len(P{\"abc\"}.X)\n}\n",
		"package a\n\nconst Size = 1\n\n//js:inline\nfunc Double(n int) int { return n * 2 }\n\nfunc Last[T any](s []T) T { return s[len(s)-1] }\n\ntype Shower interface{ Show() int }\n\ntype Err struct{ Code int }\n\nfunc (e *Err) Error() string { return \"err\" }\n\nfunc (p P) Show() int { return Size }\n",
	},
	"a/last.go": {
		"package a\n\nfunc Ptr[T any](v T) *T { return &v }\n",
		"package a\n\nfunc Ptr[T any](v T) *T { p := &v; return p }\n",
		"package a\n\nfunc Ptr[T any](v T) *T { return new(T) }\n",
		// The method clashes with Shower.
		"package a\n\nfunc Ptr[T any](v T) *T { return &v }\n\ntype alt struct{ X int }\n\nfunc (a *alt) Show() string { return \"alt\" }\n\nvar Alt any = &alt{}\n",
	},
	"b/b.go": {
		"package b\n\nimport (\n\t\"encoding/json/v2\"\n\n\t\"example.com/x/a\"\n)\n\ntype Box struct {\n\tP    a.P\n\tName string\n}\n\nfunc Decode(s string) Box {\n\tvar b Box\n\tif err := json.Unmarshal([]byte(s), &b); err != nil {\n\t\treturn Box{}\n\t}\n\treturn b\n}\n\nfunc (b Box) Both() int { return a.Touch(&global) + b.P.X }\n\nvar global = a.P{X: 1}\n\nfunc Global() *a.P { return &global }\n",
		"package b\n\nimport \"example.com/x/a\"\n\ntype Box struct {\n\tP    a.P\n\tName string\n}\n\nfunc Decode(s string) Box { return Box{Name: s} }\n\nfunc (b Box) Both() int { n := a.Touch(&global); return n + b.P.X + a.Size }\n\nvar global = a.P{X: 1}\n\nfunc Global() *a.P { return &global }\n",
		"package b\n\nimport \"example.com/x/a\"\n\ntype Box struct {\n\tP    a.P\n\tName string\n}\n\nfunc Decode(s string) Box {\n\ttype Local struct{ a.P }\n\tvar v any = Local{}\n\t_ = v\n\treturn Box{Name: s}\n}\n\nfunc (b *Box) Both() int { b.P.X = a.Double(b.P.X); return b.P.X }\n\nvar global = a.P{X: 1}\n\nfunc Global() *a.P { return &global }\n",
	},
	"c/c.go": {
		// This uses a without importing it.
		"package c\n\nimport \"example.com/x/b\"\n\nfunc Run(x b.Box) int {\n\tn := x.Both()\n\tcopied := x.P\n\tcopied.X = 7\n\tp := b.Global()\n\tn += p.Show()\n\treturn n + copied.X + x.P.X\n}\n",
		"package c\n\nimport \"example.com/x/b\"\n\nfunc Run(x b.Box) int {\n\t*b.Global() = x.P\n\treturn b.Decode(`{\"P\":{\"X\":3}}`).P.X + x.P.X\n}\n",
		"package c\n\nimport (\n\t\"encoding/json/v2\"\n\n\t\"example.com/x/b\"\n)\n\nfunc Run(x b.Box) int {\n\tdata, _ := json.Marshal([]b.Box{x})\n\tprintln(string(data))\n\treturn x.P.X\n}\n",
	},
	"main.go": {
		"package main\n\nimport (\n\t\"example.com/x/a\"\n\t\"example.com/x/b\"\n\t\"example.com/x/c\"\n)\n\nfunc use(p a.P, s a.Shower) int { n := s.Show(); return n + p.X }\n\nfunc main() {\n\tbox := b.Decode(`{\"P\":{\"X\":4}}`)\n\tprintln(c.Run(box), a.Double(a.Size), a.Last([]int{box.P.X}))\n\tprintln(use(box.P, box.P))\n\tlist := []a.P{{X: 1}}\n\tlist[0] = a.P{X: 2}\n\tp := a.Ptr(list[0])\n\tp.X++\n\tprintln(list[0].X, p.X, *a.Ptr(3))\n}\n",
		"package main\n\nimport (\n\t\"example.com/x/a\"\n\t\"example.com/x/b\"\n\t\"example.com/x/c\"\n)\n\nfunc use(p a.P, s a.Shower) int { n := s.Show(); return n + p.X }\n\nfunc main() {\n\tbox := b.Decode(`{\"P\":{\"X\":4}}`)\n\tprintln(c.Run(box), a.Double(a.Size), a.Last([]a.P{box.P}).X)\n\tprintln(use(box.P, box.P))\n}\n",
		"package main\n\nimport (\n\t\"example.com/x/a\"\n\t\"example.com/x/b\"\n)\n\nfunc main() {\n\tbox := b.Decode(\"x\")\n\tvar s a.Shower = box.P\n\t_, ok := s.(a.Shower)\n\tprintln(ok, box.P == a.P{}, a.Last([]int{1, 2}))\n}\n",
		"package main\n\nimport \"example.com/x/c\"\n\nimport \"example.com/x/b\"\n\nfunc main() { println(c.Run(b.Box{Name: \"n\"})) }\n",
	},
}

// project is a module in a temporary directory.
type project struct {
	t   *testing.T
	dir string
}

func newProject(t *testing.T) *project {
	p := &project{t, t.TempDir()}
	p.write("go.mod", "module example.com/x\n\ngo 1.27\n")
	return p
}

func (p *project) write(name, text string) {
	p.t.Helper()
	path := filepath.Join(p.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

func (p *project) config(dev bool) Config {
	return Config{Dir: p.dir, Env: []string{"GOWORK=off"}, Development: dev, SourceMaps: true}
}

// same compiles with c and with a new compiler, and checks that the results are
// the same.
func (p *project) same(c *Compiler, dev bool, pattern string) (*Result, error) {
	p.t.Helper()
	want, wantErr := Compile(p.config(dev), pattern)
	got, gotErr := c.Compile(pattern)
	if fmt.Sprint(wantErr) != fmt.Sprint(gotErr) {
		p.t.Fatalf("error differs (development %t)\n--- new compiler\n%v\n--- incremental\n%v", dev, wantErr, gotErr)
	}
	if !reflect.DeepEqual(want, got) {
		for i, f := range want.Files {
			if i >= len(got.Files) || !reflect.DeepEqual(got.Files[i], f) {
				var other File
				if i < len(got.Files) {
					other = got.Files[i]
				}
				p.t.Fatalf("output differs (development %t)\n--- new compiler: %s\n%s\n--- incremental: %s\n%s", dev, f.Path, f.Code+f.SourceMap, other.Path, other.Code+other.SourceMap)
			}
		}
		p.t.Fatalf("output differs (development %t)", dev)
	}
	return got, gotErr
}

// TestIncrementalRandom makes random edits, and checks that compiling
// incrementally always gives the same result as starting again.
func TestIncrementalRandom(t *testing.T) {
	names := []string{"a/types.go", "a/funcs.go", "a/more.go", "a/last.go", "b/b.go", "c/c.go", "main.go"}
	steps := 25
	for seed := range uint64(12) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewPCG(seed, 1))
			p := newProject(t)
			state := map[string]int{}
			for _, name := range names {
				p.write(name, variants[name][0])
			}
			dev := seed%2 == 1
			c := New(p.config(dev))
			var log []string
			t.Cleanup(func() {
				if t.Failed() {
					t.Logf("edits:\n%s", strings.Join(log, "\n"))
				}
			})
			compiled := 0
			for range steps {
				for range 1 + r.IntN(2) {
					name := names[r.IntN(len(names))]
					// Usually go back to a version without errors.
					state[name] = r.IntN(len(variants[name]))
					if r.IntN(3) == 0 {
						state[name] = 0
					}
					p.write(name, variants[name][state[name]])
					log = append(log, fmt.Sprintf("%s: %d", name, state[name]))
				}
				log = append(log, "compile")
				pattern := "."
				if r.IntN(5) == 0 {
					pattern = "./c"
				}
				if _, err := p.same(c, dev, pattern); err == nil {
					compiled++
				}
			}
			t.Logf("%d of %d compiled without errors", compiled, steps)
		})
	}
}

// TestIncrementalPairs changes one file at a time, between every two versions,
// while the others have no errors. This finds a change that goes unnoticed even
// if other changes would usually hide it.
func TestIncrementalPairs(t *testing.T) {
	names := []string{"a/types.go", "a/funcs.go", "a/more.go", "a/last.go", "b/b.go", "c/c.go", "main.go"}
	for _, name := range names {
		for _, dev := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", strings.ReplaceAll(name, "/", "_"), dev), func(t *testing.T) {
				t.Parallel()
				p := newProject(t)
				for _, name := range names {
					p.write(name, variants[name][0])
				}
				// The results of new compilers, which only depend on the version.
				type result struct {
					res *Result
					err string
				}
				list := variants[name]
				want := make([]result, len(list))
				for i, text := range list {
					p.write(name, text)
					res, err := Compile(p.config(dev), ".")
					want[i] = result{res, fmt.Sprint(err)}
					if i == 0 && err != nil {
						t.Fatalf("the first version must have no errors, or the others are not tested: %v", err)
					}
				}
				c := New(p.config(dev))
				for i := range list {
					for j := range list {
						if i == j {
							continue
						}
						for _, k := range []int{i, j} {
							p.write(name, list[k])
							res, err := c.Compile(".")
							if fmt.Sprint(err) != want[k].err || !reflect.DeepEqual(res, want[k].res) {
								t.Fatalf("version %d after %d differs from a new compiler\n%v\n%v\nwant\n%v\n%v", k, i, err, res, want[k].err, want[k].res)
							}
						}
					}
				}
			})
		}
	}
}

// steps are edits whose exact cost is checked.
var steps = []struct {
	name       string
	file, text string
	want       stats // for production
	wantDev    stats
}{
	{"nothing", "", "", stats{}, stats{}},
	{"a comment", "a/a.go", "package a\n\n// A comment.\ntype T struct{ X int }\n\nfunc F() int { return 1 }\n", stats{0, 1, 1, 1}, stats{0, 1, 1, 1}},
	{"a function's body", "a/a.go", "package a\n\ntype T struct{ X int }\n\nfunc F() int { return 2 }\n", stats{0, 1, 1, 1}, stats{0, 1, 1, 1}},
	{"a new function", "a/a.go", "package a\n\ntype T struct{ X int }\n\nfunc F() int { return g() }\n\nfunc g() int { return 3 }\n", stats{0, 1, 1, 1}, stats{0, 1, 1, 1}},
	// Importers of b do not see a, so they are not affected.
	{"an exported function", "a/a.go", "package a\n\ntype T struct{ X int }\n\nfunc F() int { return 2 }\n\nfunc G() {}\n", stats{0, 2, 2, 2}, stats{0, 2, 2, 2}},
	{"a function that waits", "a/a.go", "package a\n\ntype T struct{ X int }\n\nvar c = make(chan int, 1)\n\nfunc F() int { c <- 1; return <-c }\n\nfunc G() {}\n", stats{0, 1, 3, 3}, stats{0, 1, 3, 3}},
	{"an import", "main.go", "package main\n\nimport \"example.com/x/b\"\n\nimport \"example.com/x/other\"\n\nfunc main() { println(b.F(), other.V) }\n", stats{1, 2, 2, 2}, stats{1, 2, 2, 2}},
	{"a new file", "other/new.go", "package other\n\nconst W = 1\n", stats{1, 2, 2, 2}, stats{1, 2, 2, 2}},
	{"a file that is not built", "other/new_linux.go", "package other\n\nconst Q = 1\n", stats{1, 0, 0, 0}, stats{1, 0, 0, 0}},
	{"a test file", "other/new_test.go", "package other\n", stats{}, stats{}},
	{"go.mod", "go.mod", "module example.com/x\n\ngo 1.26\n", stats{1, 4, 4, 4}, stats{1, 4, 4, 4}},
}

func TestIncrementalSteps(t *testing.T) {
	for _, dev := range []bool{false, true} {
		t.Run(fmt.Sprint(dev), func(t *testing.T) {
			t.Parallel()
			p := newProject(t)
			p.write("a/a.go", "package a\n\ntype T struct{ X int }\n\nfunc F() int { return 1 }\n")
			p.write("b/b.go", "package b\n\nimport \"example.com/x/a\"\n\nfunc F() int { return a.F() }\n")
			p.write("other/other.go", "package other\n\nvar V = 1\n")
			p.write("main.go", "package main\n\nimport \"example.com/x/b\"\n\nfunc main() { println(b.F()) }\n")
			c := New(p.config(dev))
			if _, err := p.same(c, dev, "."); err != nil {
				t.Fatal(err)
			}
			for _, s := range steps {
				if s.file != "" {
					p.write(s.file, s.text)
				}
				if _, err := p.same(c, dev, "."); err != nil {
					t.Fatalf("%s: %v", s.name, err)
				}
				want := s.want
				if dev {
					want = s.wantDev
				}
				if c.stats != want {
					t.Errorf("changing %s: did %+v, want %+v", s.name, c.stats, want)
				}
			}
			if err := os.Remove(filepath.Join(p.dir, "other/new.go")); err != nil {
				t.Fatal(err)
			}
			if _, err := p.same(c, dev, "."); err != nil {
				t.Fatal(err)
			}
			if err := os.RemoveAll(filepath.Join(p.dir, "other")); err != nil {
				t.Fatal(err)
			}
			if _, err := p.same(c, dev, "."); err == nil || !strings.HasPrefix(err.Error(), filepath.Join(p.dir, "main.go")+":5:8: ") {
				t.Errorf("got %v, want an error in main.go for a missing package", err)
			}
		})
	}
}

// TestIncrementalExports checks that a package is generated again if only the
// names that other modules need from it change.
func TestIncrementalExports(t *testing.T) {
	p := newProject(t)
	p.write("a/a.go", "package a\n\nvar factor = 2\n\n//js:inline\nfunc Double(n int) int { return n * factor }\n\nfunc Show() { factor++; println(factor) }\n")
	main := func(call string) string {
		return "package main\n\nimport \"example.com/x/a\"\n\nfunc main() {\n\ta.Show()\n\tprintln(" + call + ")\n}\n"
	}
	p.write("main.go", main("1"))
	c := New(p.config(false))
	for _, call := range []string{"1", "a.Double(1)", "1"} {
		p.write("main.go", main(call))
		if _, err := p.same(c, false, "."); err != nil {
			t.Fatal(err)
		}
	}
}

// TestIncrementalUnusedPackage changes an API and changes it back, while a
// package that imports it is not part of the program.
func TestIncrementalUnusedPackage(t *testing.T) {
	p := newProject(t)
	const (
		a       = "package a\n\ntype T struct{ X int }\n"
		with    = "package main\n\nimport (\n\t\"example.com/x/a\"\n\t\"example.com/x/b\"\n)\n\nfunc main() { b.F(a.T{}) }\n"
		without = "package main\n\nimport \"example.com/x/a\"\n\nfunc main() { println(a.T{}.X) }\n"
	)
	p.write("b/b.go", "package b\n\nimport \"example.com/x/a\"\n\nfunc F(t a.T) { println(t.X) }\n")
	c := New(p.config(false))
	for _, files := range [][2]string{{a, with}, {a + "\nfunc New() {}\n", without}, {a, with}} {
		p.write("a/a.go", files[0])
		p.write("main.go", files[1])
		if _, err := p.same(c, false, "."); err != nil {
			t.Fatal(err)
		}
	}
}

// TestIncrementalTask changes whether a function's parameter can be async, which its
// callers depend on.
func TestIncrementalTask(t *testing.T) {
	const (
		starts = "package a\n\nfunc Run(f func()) { go func() { f() }() }\n"
		calls  = "package a\n\nfunc Run(f func()) { f() }\n"
	)
	p := newProject(t)
	p.write("a/a.go", starts)
	p.write("main.go", "package main\n\nimport (\n\t\"time\"\n\n\t\"example.com/x/a\"\n)\n\nfunc main() { a.Run(func() { time.Sleep(1) }) }\n")
	c := New(p.config(false))
	for i, step := range []struct{ a, err string }{
		{starts, ""},
		{calls, "main.go:9:21: async function used where a sync function is expected; use a named function type with //js:async"},
		{starts, ""},
	} {
		p.write("a/a.go", step.a)
		_, err := p.same(c, false, ".")
		if got := fmt.Sprint(err); err != nil && got != p.dir+"/"+step.err || err == nil && step.err != "" {
			t.Fatalf("step %d: got error %v, want %q", i, err, step.err)
		}
	}
}

// TestIncrementalClash adds a type whose method has the same name as one that
// another package checks for, but another signature. Only the modules that are
// involved change.
func TestIncrementalClash(t *testing.T) {
	const (
		number = "package a\n\ntype N struct{ X int }\n\nfunc (n *N) Get() int { return n.X }\n\nfunc New() any { return &N{1} }\n"
		text   = "package b\n\ntype T struct{ X string }\n\nfunc New() any { return &T{\"b\"} }\n"
		clash  = text + "\nfunc (t *T) Get() string { return t.X }\n"
		waits  = text + "\nvar c = make(chan int, 1)\n\nfunc (t *T) Get() int { return <-c }\n"
	)
	for _, dev := range []bool{false, true} {
		t.Run(fmt.Sprint(dev), func(t *testing.T) {
			t.Parallel()
			p := newProject(t)
			p.write("a/a.go", number)
			p.write("b/b.go", text)
			p.write("check/check.go", "package check\n\nfunc Int(v any) bool {\n\t_, ok := v.(interface{ Get() int })\n\treturn ok\n}\n")
			p.write("other/other.go", "package other\n\nfunc F(v any) bool {\n\t_, ok := v.(interface{ Set() })\n\treturn ok\n}\n")
			p.write("main.go", "package main\n\nimport (\n\t\"example.com/x/a\"\n\t\"example.com/x/b\"\n\t\"example.com/x/check\"\n\t\"example.com/x/other\"\n)\n\nfunc main() { println(check.Int(a.New()), check.Int(b.New()), other.F(1)) }\n")
			c := New(p.config(dev))
			for i, step := range []struct {
				b    string
				want stats
				err  string
			}{
				{text, stats{1, 5, 5, 5}, ""},
				{clash, stats{0, 2, 2, 4}, ""}, // a, b, check, and main, which imports b
				{clash + "\n// A comment.\n", stats{0, 1, 1, 1}, ""},
				{waits, stats{0, 2, 2, 0}, "check/check.go:4:14: async method b.T.Get could be called after this check, which expects it to be sync; add //js:async to the interface's method"},
				{text, stats{0, 2, 2, 2}, ""}, // a and check have been like this before,
			} {
				p.write("b/b.go", step.b)
				_, err := p.same(c, dev, ".")
				if got := fmt.Sprint(err); err != nil && got != p.dir+"/"+step.err || err == nil && step.err != "" {
					t.Fatalf("step %d: got error %v, want %q", i, err, step.err)
				}
				if c.stats != step.want {
					t.Errorf("step %d: did %+v, want %+v", i, c.stats, step.want)
				}
			}
		})
	}
}

// TestIncrementalSubslice changes whether a function returns a subslice, which
// decides whether another package can write to it.
func TestIncrementalSubslice(t *testing.T) {
	const (
		copies = "package a\n\nimport \"slices\"\n\nfunc Head(s []int) []int { return slices.Clone(s[:1]) }\n"
		shares = "package a\n\nfunc Head(s []int) []int { return s[:1] }\n"
	)
	p := newProject(t)
	p.write("a/a.go", copies)
	p.write("main.go", "package main\n\nimport \"example.com/x/a\"\n\nfunc main() {\n\ts := []int{1, 2}\n\ta.Head(s)[0] = 3\n\tprintln(s[0])\n}\n")
	c := New(p.config(false))
	for i, step := range []struct{ a, err string }{
		{copies, ""},
		{shares, "main.go:7:2: write through subslice; use slices.Clone"},
		{copies, ""},
	} {
		p.write("a/a.go", step.a)
		_, err := p.same(c, false, ".")
		if got := fmt.Sprint(err); err != nil && got != p.dir+"/"+step.err || err == nil && step.err != "" {
			t.Fatalf("step %d: got error %v, want %q", i, err, step.err)
		}
	}
}

// TestIncrementalJSON changes what a generic struct needs to know to be decoded, which the
// structs of other packages that contain it must pass on.
func TestIncrementalJSON(t *testing.T) {
	p := newProject(t)
	inner := "package inner\n\ntype Inner[T any] struct {\n\tN int\n\tV FIELD\n}\n"
	p.write("inner/inner.go", strings.Replace(inner, "FIELD", "int", 1))
	p.write("outer/outer.go", "package outer\n\nimport \"example.com/x/inner\"\n\ntype Outer[T any] struct{ In inner.Inner[T] }\n")
	p.write("get/get.go", "package get\n\nimport (\n\t\"encoding/json/v2\"\n\n\t\"example.com/x/outer\"\n)\n\nfunc Get[T any](text string) outer.Outer[T] {\n\tvar v outer.Outer[T]\n\t_ = json.Unmarshal([]byte(text), &v)\n\treturn v\n}\n\nfunc Put(v outer.Outer[string]) string {\n\tdata, _ := json.Marshal(v)\n\treturn string(data)\n}\n")
	p.write("main.go", "package main\n\nimport \"example.com/x/get\"\n\nfunc main() { println(get.Put(get.Get[string](`{}`))) }\n")
	for _, dev := range []bool{false, true} {
		c := New(p.config(dev))
		for _, field := range []string{"int", "T", "[]T", "*T", "int", "*Inner[T]", "map[string]*T", "string"} {
			p.write("inner/inner.go", strings.Replace(inner, "FIELD", field, 1))
			if _, err := p.same(c, dev, "."); err != nil {
				t.Fatal(field, err)
			}
		}
	}
}

// TestIncrementalMarshalJSON changes whether a method has a function that returns the value,
// which other packages call.
func TestIncrementalMarshalJSON(t *testing.T) {
	p := newProject(t)
	kind := "package kind\n\nimport \"encoding/json/v2\"\n\ntype Kind int\n\nfunc (k Kind) MarshalJSON() ([]byte, error) {\n\tBODY\n}\n\nvar _, _ = json.Marshal(1)\n"
	p.write("main.go", "package main\n\nimport (\n\t\"encoding/json/v2\"\n\n\t\"example.com/x/kind\"\n)\n\nfunc main() {\n\tdata, _ := json.Marshal([]kind.Kind{1})\n\tprintln(string(data))\n}\n")
	for _, dev := range []bool{false, true} {
		var c *Compiler
		for _, body := range []string{"return json.Marshal(int(k))", "return []byte(`2`), nil", "return json.Marshal(struct{ K int }{int(k)})", "data, err := json.Marshal(3)\n\treturn data, err"} {
			p.write("kind/kind.go", strings.Replace(kind, "BODY", body, 1))
			if c == nil {
				c = New(p.config(dev))
			}
			if _, err := p.same(c, dev, "."); err != nil {
				t.Fatal(body, err)
			}
		}
	}
}

// TestIncrementalEmbedded changes the fields of a struct that another package embeds.
func TestIncrementalEmbedded(t *testing.T) {
	p := newProject(t)
	p.write("main.go", "package main\n\nimport (\n\t\"encoding/json/v2\"\n\n\t\"example.com/x/mid\"\n)\n\ntype Outer struct {\n\tmid.Mid\n\tID int\n}\n\nfunc main() {\n\tvar o Outer\n\t_ = json.Unmarshal([]byte(`{}`), &o)\n\tdata, _ := json.Marshal(o)\n\tprintln(string(data))\n}\n")
	p.write("mid/mid.go", "package mid\n\nimport \"example.com/x/base\"\n\ntype Mid struct{ *base.Base }\n")
	base := "package base\n\ntype Base struct {\n\tFIELDS\n}\n"
	for _, dev := range []bool{false, true} {
		var c *Compiler
		for _, fields := range []string{"A int", "A, ID int", "A int `json:\"b\"`", "A int\n\tB string", "A int `json:\"ID\"`\n\tC int"} {
			p.write("base/base.go", strings.Replace(base, "FIELDS", fields, 1))
			if c == nil {
				c = New(p.config(dev))
			}
			if _, err := p.same(c, dev, "."); err != nil {
				t.Fatal(fields, err)
			}
		}
	}
}
