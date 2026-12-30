package compiler

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestDecls checks that the declarations of each module are its whole code, and
// that functions and classes are valid as an expression.
func TestDecls(t *testing.T) {
	dirs, err := filepath.Glob("testdata/run/*")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			var exprs strings.Builder
			for _, dev := range []bool{false, true} {
				res, err := Compile(Config{JSONv1: true, Development: dev}, "./"+dir)
				if err != nil {
					t.Fatal(err)
				}
				for _, f := range res.Files {
					rest := f.Code
					for _, d := range f.Decls {
						if d.Code == "" {
							if d.Kind != TypeDecl || d.Type == "" {
								t.Errorf("%s: %+v has no code", f.Path, d)
							}
							continue
						}
						for _, lit := range d.Funcs {
							text := d.Code[lit.Start:lit.End]
							fmt.Fprintf(&exprs, "(%s);\n", text)
							if !strings.Contains(text, "=>") || lit.Returned && !strings.HasSuffix(d.Code[:lit.Start], "return ") {
								t.Errorf("%s: %q is not a literal", f.Path, text)
							}
						}
						before, after, ok := strings.Cut(rest, d.Code)
						for line := range strings.Lines(before) {
							if line = strings.TrimSpace(strings.TrimPrefix(line, "export ")); line != "" && (f.Package != "" || !strings.HasPrefix(line, "//")) {
								ok = false
							}
						}
						if !ok || d.Exported != strings.HasSuffix(before, "export ") {
							t.Fatalf("%s: %+v is not next in\n%s", f.Path, d, rest)
						}
						rest = after
						if d.Kind == FuncDecl || d.Kind == TypeDecl {
							fmt.Fprintf(&exprs, "(%s);\n", d.Code)
						}
						if d.JS == "" && d.Kind != InitDecl && d.Kind != ExportList && !strings.HasPrefix(d.Code, "const [") {
							t.Errorf("%s: %+v has no name", f.Path, d)
						}
					}
					if strings.TrimSpace(rest) != "" {
						t.Errorf("%s: %q is not in a declaration", f.Path, rest)
					}
				}
			}
			file := filepath.Join(t.TempDir(), "exprs.mjs")
			if err := os.WriteFile(file, []byte(exprs.String()), 0o644); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command("node", "--check", file).CombinedOutput(); err != nil {
				t.Errorf("%s", out)
			}
		})
	}
}

// TestDiff checks how edits to a program are described.
func TestDiff(t *testing.T) {
	const program = `package main

import "strings"

type item struct{ n int }

type named struct{ s string }

func (n *named) String() string { return n.s }

type stringer interface{ String() string }

type id int

const limit = 5

var count = 1

func helper(i item) int { return i.n }

func main() {
	var s stringer = &named{s: strings.ToUpper("a")}
	println(s.String(), helper(item{n: count}), limit)
}
`
	for _, test := range []struct{ name, old, new, want string }{
		{"nothing", "", "", ""},
		{"comment", "func helper", "// comment\nfunc helper", ""},
		{"body", "return i.n", "return i.n + 1", "changed func helper"},
		{"signature only", "const limit", "func (n id) add(m int) {}\n\nconst limit", "added func id.add\nchanged type id"},
		{"blank function", "type id int", "type id int\n\nfunc _() {}", ""},
		{"constant", "limit = 5", "limit = 6", "changed const limit"},
		{"variable", "count = 1", "count = 2", "changed var count"},
		{"variable type", "var count = 1", "var count int = 1.0", ""},
		{"field", "item struct{ n int }", "item struct{ n, m int }", "changed func main\nchanged type item"},
		{"field type only", "s string }", "s id2 }\n\ntype id2 = string", "changed type named\nadded type id2"},
		{"type without code", "type id int", "type id string", "changed type id"},
		{"class field", "s string }", "s string; x int }", "changed type named\nchanged func main"},
		{"new function", "func helper", "func more() {}\n\nfunc helper", "added func more"},
		{"removed type", "type id int", "", "removed type id"},
		{"init", "func helper", "func init() { count++ }\n\nfunc helper", "changed var count\nadded init "},
		{"polyfill", "return i.n }", "return i.n / limit / i.n }", "added import \nchanged func helper"},
		{"import", "strings.ToUpper(\"a\")", "\"a\"", "changed func main"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			write := func(name, text string) {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write("go.mod", "module example.com/x\n\ngo 1.27\n")
			write("main.go", program)
			c := New(Config{Dir: dir, Development: true, SourceMaps: true})
			old, err := c.Compile(".")
			if err != nil {
				t.Fatal(err)
			}
			text := strings.Replace(program, test.old, test.new, 1)
			if test.name == "import" {
				text = strings.Replace(text, "import \"strings\"\n", "", 1)
			}
			write("main.go", text)
			res, err := c.Compile(".")
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, ch := range Diff(old, res) {
				op, d := "changed", ch.New
				if ch.Old == nil {
					op = "added"
				} else if ch.New == nil {
					op, d = "removed", ch.Old
				}
				got = append(got, fmt.Sprintf("%s %s %s", op, d.Kind, d.Name))
			}
			if got := strings.Join(got, "\n"); got != test.want {
				t.Errorf("got\n%s\nwant\n%s", got, test.want)
			}
		})
	}
}

// TestOutput checks that Config.Output is called once for each version of a
// module, and that its changes are kept.
func TestOutput(t *testing.T) {
	p := newProject(t)
	for name, list := range variants {
		p.write(name, list[0])
	}
	calls := map[string]int{}
	var fail error
	c := New(Config{Dir: p.dir, Development: true, SourceMaps: true, Output: func(f *File) error {
		calls[f.Path]++
		f.Code += "// " + f.Path + "\n"
		return fail
	}})
	check := func(want string) *Result {
		t.Helper()
		clear(calls)
		res, err := c.Compile(".")
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(calls); got != want {
			t.Errorf("called for %s, want %s", got, want)
		}
		for _, f := range res.Files {
			end := "// " + f.Path + "\n"
			if f.SourceMap != "" {
				end += "//# sourceMappingURL=" + filepath.Base(f.Path) + ".map\n"
			}
			if !strings.HasSuffix(f.Code, end) {
				t.Errorf("%s does not end with %q", f.Path, end)
			}
			for _, d := range f.Decls {
				if strings.Contains(d.Code, end) {
					t.Errorf("%s: the declaration %s was changed", f.Path, d.JS)
				}
			}
		}
		return res
	}
	check("map[a.js:1 b.js:1 c.js:1 encoding/json/v2.js:1 main.js:1 polyfills.js:1]")
	check("map[]")
	p.write("c/c.go", strings.Replace(variants["c/c.go"][0], "copied.X = 7", "copied.X = 8", 1))
	check("map[c.js:1]")
	fail = errors.New("no")
	p.write("c/c.go", variants["c/c.go"][1])
	for range 2 { // the failure must not be kept
		if _, err := c.Compile("."); !errors.Is(err, fail) {
			t.Errorf("got %v, want %v", err, fail)
		}
	}
}

// TestFuncs checks which function literals are returned by their declaration.
func TestFuncs(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"go.mod": "module example.com/x\n\ngo 1.27\n",
		"main.go": `package main

func each(yield func(int)) { yield(1) }

func setup(flip bool) func() int {
	n := 0
	each(func(i int) { n += i })
	inner := func() func() int { return func() int { return 1 } }
	if flip {
		return func() int { return inner()() }
	}
	return func() int { return n }
}

var Named = func() func() { return func() {} }

func main() { println(setup(false)(), setup(true)()) }
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Compile(Config{Dir: dir, Env: []string{"GOWORK=off"}, Development: true}, ".")
	if err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	for _, d := range res.Files[0].Decls {
		for _, f := range d.Funcs {
			fmt.Fprintf(&got, "%s %v %s\n", d.Name, f.Returned, strings.Join(strings.Fields(d.Code[f.Start:f.End]), " "))
		}
	}
	want := `Named false () => () => {}
Named false () => {}
setup false () => () => 1
setup false () => 1
setup true () => inner()()
setup true () => n
`
	if got.String() != want {
		t.Errorf("got\n%s\nwant\n%s", got.String(), want)
	}
}

// TestDevelopmentForm checks what Config.Development promises to tools that change a
// program while it runs, such as Kwyte.
func TestDevelopmentForm(t *testing.T) {
	p := newProject(t)
	p.write("lib/lib.go", "package lib\n\nfunc Name() string { return \"lib\" }\n\nfunc Later() { c := make(chan int); <-c }\n")
	main := `package main

import "example.com/x/lib"

type point struct{ x, y int }

func (p *point) Sum() int { return p.x + p.y }

type number int

func (n number) Twice() int { return int(n) * 2 }

func each(yield func(int) bool) { yield(1) }

func main() {
	for i := range each {
		println(i)
	}
	println((&point{1, 2}).Sum(), number(2).Twice(), lib.Name())
	lib.Later()
}
`
	cfg := p.config(true)
	cfg.Polyfills = "own/all.js"
	compile := func(text string) *Result {
		t.Helper()
		p.write("main.go", text)
		res, err := Compile(cfg, ".")
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := compile(main)
	constructors := map[string]string{}
	constructor := regexp.MustCompile(`constructor\(.*`)
	starts, imports, polyfills := 0, 0, ""
	for _, f := range res.Files {
		if f.Package == "" {
			if f.Path != cfg.Polyfills {
				t.Errorf("the polyfills are in %s", f.Path)
			}
			polyfills = f.Code
			continue
		}
		for _, d := range f.Decls {
			ok := true
			switch {
			case d.Kind == FuncDecl:
				ok = regexp.MustCompile(`^(async )?function\*? ` + regexp.QuoteMeta(d.JS) + `\(`).MatchString(d.Code)
			case d.Kind == TypeDecl && d.Code != "":
				ok = strings.HasPrefix(d.Code, "class "+d.JS+" ") && !strings.Contains(d.Code, "static ")
				constructors[d.Name] = constructor.FindString(d.Code)
			case d.Kind == ImportDecl && d.Name != "":
				ok = strings.HasPrefix(d.Code, "import * as "+d.JS+" from ")
			case d.Kind == ImportDecl:
				imports++
				ok = strings.HasPrefix(d.Code, "import { ") && strings.Contains(d.Code, "/own/all.js\"")
			case d.Kind == InitDecl && d.Name == "main":
				starts++
			}
			if !ok {
				t.Errorf("%s: %s %s has the code %s", f.Path, d.Kind, d.JS, d.Code)
			}
		}
	}
	if starts != 1 || imports == 0 || constructors["point"] == "" {
		t.Errorf("%d calls of main, %d imports of polyfills, and the constructors %q", starts, imports, constructors)
	}
	for _, f := range compile(strings.Replace(main, "return p.x + p.y", "return p.x * p.y", 1)).Files {
		for _, d := range f.Decls {
			if f.Package != "" && d.Kind == TypeDecl && d.Code != "" && constructor.FindString(d.Code) != constructors[d.Name] {
				t.Errorf("the constructor of %s changed with a method", d.Name)
			}
		}
	}
	for _, f := range compile("package main\n\nfunc main() {}\n").Files {
		if f.Package == "" && f.Code != polyfills {
			t.Error("the polyfills depend on the program")
		}
	}

	for _, name := range []string{"../all.js", "/all.js", "all"} {
		cfg.Polyfills = name
		if _, err := Compile(cfg, "."); err == nil || !strings.Contains(err.Error(), "Config.Polyfills") {
			t.Errorf("%s: got %v", name, err)
		}
	}
	cfg.Polyfills = "main.js"
	if _, err := Compile(cfg, "."); err == nil || !strings.Contains(err.Error(), "would both be compiled to main.js") {
		t.Errorf("got %v", err)
	}
}
