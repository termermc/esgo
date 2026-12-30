package compiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestBundleRun checks that bundled programs do the same as native Go.
func TestBundleRun(t *testing.T) {
	bin := t.TempDir()
	dirs, err := filepath.Glob("testdata/run/*")
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"build", "-o", bin + "/"}
	for _, d := range dirs {
		args = append(args, "./"+d)
	}
	if out, err := exec.Command("go", args...).CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	for _, dir := range dirs {
		name := filepath.Base(dir)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want, err := exec.Command(filepath.Join(bin, name)).CombinedOutput()
			if err != nil {
				t.Fatalf("native: %v\n%s", err, want)
			}
			for _, dev := range []bool{false, true} {
				res, err := Compile(Config{JSONv1: true, Development: dev, Bundle: true, SourceMaps: true}, "./"+dir)
				if err != nil {
					t.Fatal(err)
				}
				out := t.TempDir()
				writeResult(t, out, res)
				got, err := exec.Command("node", filepath.Join(out, res.Entries[0])).CombinedOutput()
				if err != nil {
					t.Errorf("node (development %t): %v\n%.3000s", dev, err, got)
				} else if string(got) != string(want) {
					t.Errorf("output differs (development %t)\n--- go\n%s--- js\n%s", dev, want, got)
				}
			}
		})
	}
}

func bundled(t *testing.T, dir string, patterns ...string) *Result {
	t.Helper()
	res, err := Compile(Config{Dir: dir, Env: []string{"GOWORK=off"}, Bundle: true, SourceMaps: true}, patterns...)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Files {
		if f.SourceMap != "" {
			checkMap(t, f.Path, f.Code, f.SourceMap)
		}
	}
	return res
}

// with returns the file that has a package.
func with(t *testing.T, res *Result, pkg string) File {
	t.Helper()
	for _, f := range res.Files {
		if slices.Contains(f.Packages, pkg) {
			return f
		}
	}
	t.Fatalf("no file has %s", pkg)
	return File{}
}

// TestBundleChunks checks which files packages are in, and when their names change.
func TestBundleChunks(t *testing.T) {
	dir, write := dynamicProgram(t, map[string]string{
		"main.go": `package main

import (
	"x/base"
	//js:dynamic
	"x/one"
	_ "x/plug"
	//js:dynamic
	"x/two"

	"pkg.termer.net/esgo/meta"
)

func main() {
	println("start", base.Names())
	meta.MustDyn(func() {
		println(one.Value().Get(), one.Text)
		println(two.Value(), one.Value() == base.New(1))
	})
	meta.MustDyn(func() { two.Later() })
}
`,
		"base/base.go": "package base\n\ntype T struct{ X int }\n\nfunc (t T) Get() int { return t.X * 10 }\n\nfunc New(x int) T { return T{x} }\n\nvar names string\n\nfunc Add(s string) { names += s }\n\nfunc Names() string { return names }\n",
		"plug/plug.go": "package plug\n\nimport \"x/base\"\n\nfunc init() { base.Add(\"plug\") }\n",
		"both/both.go": "package both\n\nvar calls int\n\nfunc Call() int { calls++; return calls }\n",
		"one/one.go":   "package one\n\nimport (\n\t\"x/base\"\n\t\"x/both\"\n)\n\nconst Text = \"a constant that is too long to repeat\"\n\nfunc Value() base.T { return base.New(both.Call()) }\n",
		"two/two.go":   "package two\n\nimport \"x/both\"\n\nfunc init() { println(\"two\") }\n\nfunc Value() int { return both.Call() }\n\nfunc Later() { println(\"later\", Value()) }\n",
	})
	// Unlike in native Go, two is not initialized before it is needed.
	const want = "start plug\ntwo\n10 a constant that is too long to repeat\n2 false\nlater 4\n"
	run := func(want string) *Result {
		t.Helper()
		res := bundled(t, dir, ".")
		out := t.TempDir()
		writeResult(t, out, res)
		if got, err := runIn(out, "node", res.Entries[0]); err != nil || got != want {
			t.Errorf("%v\n%s\nwant\n%s", err, got, want)
		}
		return res
	}
	res := run(want)
	if len(res.Files) != 4 {
		t.Errorf("got %d files, want 4", len(res.Files))
	}
	// main always loads base before one, so they need no file for it.
	if got, want := with(t, res, "x/base").Path, res.Entries[0]; got != want {
		t.Errorf("base is in %s, want %s", got, want)
	}
	if f := with(t, res, "x/both"); f.Package != "" || !strings.HasPrefix(f.Path, "shared-") {
		t.Errorf("both is in %s, for %q", f.Path, f.Package)
	}
	if f := with(t, res, "x/one"); f.Package != "x/one" || !strings.HasPrefix(f.Path, "one-") {
		t.Errorf("one is in %s, for %q", f.Path, f.Package)
	}

	paths := func(res *Result) (out []string) {
		for _, pkg := range []string{"x", "x/one", "x/two", "x/both"} {
			out = append(out, with(t, res, pkg).Path)
		}
		return out
	}
	before := paths(res)
	if again := paths(run(want)); !slices.Equal(again, before) {
		t.Errorf("names changed without a reason: %s, %s", before, again)
	}
	write("two/two.go", "package two\n\nimport \"x/both\"\n\nfunc init() { println(\"TWO\") }\n\nfunc Value() int { return both.Call() }\n\nfunc Later() { println(\"later\", Value()) }\n")
	after := paths(run(strings.Replace(want, "two", "TWO", 1)))
	// one imports main's file, which loads two.
	for i, changed := range []bool{true, true, true, false} {
		if (before[i] != after[i]) != changed {
			t.Errorf("%s became %s", before[i], after[i])
		}
	}
}

// TestBundleWaiting checks that main can wait for a file that imports its own.
func TestBundleWaiting(t *testing.T) {
	dir, _ := dynamicProgram(t, map[string]string{
		"main.go":      "package main\n\nimport (\n\t\"x/base\"\n\t//js:dynamic\n\t\"x/lazy\"\n\n\t\"pkg.termer.net/esgo/meta\"\n)\n\nfunc main() {\n\tprintln(base.Next())\n\tmeta.MustDyn(func() { println(lazy.Get()) })\n\tprintln(base.Next())\n}\n",
		"base/base.go": "package base\n\nvar n int\n\nfunc Next() int { n++; return n }\n",
		"lazy/lazy.go": "package lazy\n\nimport \"x/base\"\n\nfunc Get() int { return base.Next() * 10 }\n",
	})
	res := bundled(t, dir, ".")
	if len(res.Files) != 2 {
		t.Errorf("got %d files, want 2", len(res.Files))
	}
	out := t.TempDir()
	writeResult(t, out, res)
	if got, err := runIn(out, "node", res.Entries[0]); err != nil || got != "1\n20\n3\n" {
		t.Errorf("%v\n%s", err, got)
	}
}

// TestBundleExports checks several entries, one of which is for other modules.
func TestBundleExports(t *testing.T) {
	dir, _ := dynamicProgram(t, map[string]string{
		"lib/lib.go":  "package lib\n\nimport \"x/base\"\n\n// Short names could be the same as these.\nconst T = 5\n\nvar N = base.Next()\n\nfunc R(x int) int { return x + base.Next() }\n\ntype I struct{ X int }\n\nfunc (i *I) Add() { i.X++ }\n",
		"cmd/main.go": "package main\n\nimport (\n\t\"x/base\"\n\t\"x/lib\"\n)\n\nfunc main() { println(base.Next(), lib.R(lib.T)) }\n",
		"base/b.go":   "package base\n\nvar n int\n\nfunc Next() int { n++; return n }\n",
	})
	res := bundled(t, dir, "./cmd", "./lib")
	out := t.TempDir()
	writeResult(t, out, res)
	i := slices.IndexFunc(res.Files, func(f File) bool { return f.Package == "x/cmd" })
	if got, err := runIn(out, "node", res.Files[i].Path); err != nil || got != "2 8\n" {
		t.Errorf("%v\n%s", err, got)
	}
	script := `import("./` + with(t, res, "x/lib").Path + `").then((m) => { const i = { X: 1 }; m.I_Add(i); console.log(m.T, m.N, m.R(1), i.X) })`
	if got, err := runIn(out, "node", "-e", script); err != nil || got != "5 1 3 2\n" {
		t.Errorf("%v\n%s", err, got)
	}
}

// TestBundleImports checks imports of modules that are not compiled.
func TestBundleImports(t *testing.T) {
	dir, _ := dynamicProgram(t, map[string]string{
		"main.go":   "package main\n\nimport (\n\t\"x/ext\"\n\t//js:dynamic\n\t\"x/late\"\n\n\t\"pkg.termer.net/esgo/meta\"\n)\n\nvar path = meta.Import(\"node:path\")\n\nvar _ = meta.Import(\"node:os\")\n\nfunc main() {\n\tprintln(path.Call(\"basename\", \"/a/b\").String(), ext.F(1))\n\tmeta.MustDyn(func() { println(late.F(2)) })\n}\n",
		"ext/e.go":  "package ext\n\nfunc F(x int) int { return x }\n",
		"late/l.go": "package late\n\nfunc F(x int) int { return x }\n",
	})
	res, err := Compile(Config{Dir: dir, Env: []string{"GOWORK=off"}, Bundle: true, External: map[string]string{
		"x/ext": "data:text/javascript,export const F = (x) => x + 100", "x/late": "data:text/javascript,export const F = (x) => x + 200",
	}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	writeResult(t, out, res)
	if got, err := runIn(out, "node", res.Entries[0]); err != nil || got != "b 101\n202\n" {
		t.Errorf("%v\n%s\n%s", err, got, res.Files[0].Code)
	}
	var kinds []string
	for _, i := range res.Files[0].Imports {
		kind := i.Package
		if i.Dynamic {
			kind += " dynamic"
		}
		kinds = append(kinds, kind)
	}
	if !slices.Equal(kinds, []string{"x/ext", "", "", "x/late dynamic"}) {
		t.Errorf("imports are %q", kinds)
	}
}

// BenchmarkBundle measures the time to bundle a program that is compiled already.
func BenchmarkBundle(b *testing.B) {
	for _, maps := range []bool{false, true} {
		b.Run(fmt.Sprintf("sourcemaps=%t", maps), func(b *testing.B) {
			cfg := Config{Dir: "../example", Bundle: true, SourceMaps: maps}
			patterns := []string{"./browser"}
			if dir := os.Getenv("ESGO_BENCH_DIR"); dir != "" {
				cfg.Dir, patterns = dir, []string{os.Getenv("ESGO_BENCH_PACKAGE")}
				cfg.Env = []string{"GOWORK=off"}
			}
			c := New(cfg)
			if _, err := c.Compile(patterns...); err != nil {
				b.Fatal(err)
			}
			roots := []*source{c.program.lowered[len(c.program.lowered)-1].source}
			for b.Loop() {
				if _, _, err := c.program.generate(roots); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
