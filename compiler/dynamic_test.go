package compiler

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// dynamicProgram returns the directory of a program, and a function that changes
// a file.
func dynamicProgram(t *testing.T, files map[string]string) (string, func(name, text string)) {
	t.Helper()
	meta, err := filepath.Abs("../meta")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module x\n\ngo 1.27.4\n\nrequire pkg.termer.net/esgo/meta v0.0.0\n\nreplace pkg.termer.net/esgo/meta => "+meta+"\n")
	for name, text := range files {
		write(name, text)
	}
	return dir, write
}

const lazyPackage = `package lazy

import "errors"

type Plain struct{ X int }

type Outer struct{ In Plain }

type Method struct{ X int }

func (m Method) Get() int { return m.X }

type ID int

func (i ID) Get() int { return int(i) }

//js:typed
type Typed struct{ X int }

type Getter interface{ Get() int }

func New() Method { return Method{1} }

var ErrFailed = errors.New("failed")

func Use(args ...any) {}
`

// TestDynamicNeeds checks which uses of a dynamic package's types need its code.
func TestDynamicNeeds(t *testing.T) {
	const suffix = " outside of meta.Dyn or meta.MustDyn, because its package is imported dynamically"
	for _, test := range []struct{ name, decls, body, want string }{
		{"plain", "", "p := lazy.Plain{1}; q := p; q.X++; var v any = p; println(q.X, v != nil)", ""},
		{"pointer", "", "p := &lazy.Plain{1}; p.X++; println(p.X)", ""},
		{"types only", "type own struct{ m *lazy.Method; list []lazy.Method; f func(lazy.Typed) lazy.ID }", "var o own; println(o.m == nil)", ""},
		{"interface", "", "var g lazy.Getter; if g != nil { println(g.Get()) }", ""},
		{"nested literal", "", "o := lazy.Outer{lazy.Plain{1}}; println(o.In.X)", ""},
		{"nested copy", "", "o := lazy.Outer{}; p := o; p.In.X++; println(o.In.X)", "lazy.Outer cannot be copied"},
		{"methods", "", "m := lazy.Method{1}; println(m.X)", "lazy.Method has methods or //js:typed, so it cannot be created"},
		{"zero value", "type own struct{ m lazy.Method }", "var o own; println(o.m.X)", "lazy.Method has methods or //js:typed, so it cannot be created"},
		{"typed", "", "v := lazy.Typed{1}; println(v.X)", "lazy.Typed has methods or //js:typed, so it cannot be created"},
		{"check", "", "var v any; _, ok := v.(lazy.Typed); println(ok)", "lazy.Typed cannot be checked for"},
		{"in an interface", "", "var g lazy.Getter = lazy.ID(1); println(g != nil)", "lazy.ID has methods, so it cannot be stored in an interface"},
		{"compare", "", "a, b := lazy.Plain{1}, lazy.Plain{2}; println(a == b)", "lazy.Plain cannot be compared"},
		{"compare inside another", "type own struct{ p lazy.Plain }", "meta.MustDyn(func() { a, b := own{}, own{}; lazy.Use(); println(a == b) })", "lazy.Plain cannot be compared"},
		{"JSON", "", "var p lazy.Plain; println(json.Unmarshal([]byte(`{}`), &p) == nil)", "lazy.Plain cannot be decoded from JSON"},
		{"JSON encoding", "", "_, err := json.Marshal([]lazy.Plain{{1}}); println(err == nil)", "lazy.Plain cannot be encoded as JSON"},
		{"embedded", "type own struct{ lazy.Method }\ntype getter interface{ Get() int }", "var o *own; var g getter = o; println(g != nil)", "this needs lazy.Method.Get, which cannot be used"},
		{"all of it in Dyn", "", "meta.MustDyn(func() { data, _ := json.Marshal(lazy.Method{1}); println(string(data)); m := lazy.Method{1}; var g lazy.Getter = lazy.ID(1); var v any = lazy.Typed{1}; _, ok := v.(lazy.Typed); println(m.Get(), g.Get(), ok, lazy.Plain{} == lazy.Plain{}) })", ""},
		{"only a type in Dyn", "", "meta.MustDyn(func() { var v any = lazy.Typed{1}; println(v != nil) })", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			std := ""
			if strings.Contains(test.body, "json.") {
				std = "\t\"encoding/json\"\n"
			}
			if strings.Contains(test.body, "meta.") {
				std += "\t\"pkg.termer.net/esgo/meta\"\n"
			}
			dir, _ := dynamicProgram(t, map[string]string{
				"lazy/lazy.go": lazyPackage,
				"main.go":      "package main\n\nimport (\n\t//js:dynamic\n\t\"x/lazy\"\n" + std + ")\n\n" + test.decls + "\n\nfunc main() { " + test.body + " }\n",
			})
			// The rules must not depend on the kind of build.
			for _, dev := range []bool{false, true} {
				res, err := Compile(Config{Dir: dir, Env: []string{"GOWORK=off"}, Development: dev}, ".")
				if test.want == "" {
					if err != nil {
						t.Fatalf("development %t: %v", dev, err)
					}
					out := t.TempDir()
					writeResult(t, out, res)
					want, _ := runIn(dir, "go", "run", ".")
					if got, err := runIn(out, "node", "main.js"); err != nil || got != want {
						t.Errorf("development %t: %v\n%s\nwant\n%s", dev, err, got, want)
					}
					for _, i := range fileOf(t, res, "main.js").Imports {
						if i.Package == "x/lazy" && !i.Dynamic {
							t.Error("lazy is imported statically")
						}
					}
					continue
				}
				var errs Errors
				if !errors.As(err, &errs) {
					t.Fatalf("development %t: got %v, want an error", dev, err)
				}
				for _, e := range errs {
					if e.Message != test.want+suffix || e.Pos.Line < 6 {
						t.Errorf("development %t: got %s\nwant %s", dev, e, test.want+suffix)
					}
				}
			}
		})
	}
}

func runIn(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func fileOf(t *testing.T, res *Result, path string) File {
	t.Helper()
	for _, f := range res.Files {
		if f.Path == path {
			return f
		}
	}
	t.Fatalf("no file %s", path)
	return File{}
}

// TestDynamic checks what happens if loading fails, how imports are listed, and
// that a package can become dynamic.
func TestDynamic(t *testing.T) {
	files := map[string]string{
		"lazy/lazy.go": lazyPackage,
		"nav/nav.go":   "package nav\n\nfunc Go() int {\n\tfor range 3 {\n\t\tprintln(\"nav\")\n\t}\n\treturn 1\n}\n",
		"main.go": `package main

import (
	"errors"
	//js:dynamic
	"x/lazy"
	"x/nav"

	"pkg.termer.net/esgo/meta"
)

func load() (n int, err error) {
	err = meta.Dyn(func() { n = lazy.New().X })
	return n, err
}

func panics() {
	defer func() { println("recovered", recover() != nil) }()
	meta.MustDyn(func() {
		if lazy.New().X == 1 {
			return
		}
		println("not reached")
	})
}

func failsInside() {
	defer func() { println("inside", recover().(error).Error()) }()
	err := meta.Dyn(func() {
		lazy.Use()
		panic(errors.New("mine"))
	})
	println("not reached", err)
}

func main() {
	lazy := lazy.Plain{X: 5} // the same name as the package
	nav.Go()
	n, err := load()
	println(n, err != nil, lazy.X)
	panics()
	failsInside()
	done := make(chan bool)
	go preload(done)
	println(<-done)
}

func preload(done chan bool) {
	err := meta.Dyn(func() { _ = lazy.New })
	done <- err == nil
}
`,
	}
	dir, write := dynamicProgram(t, files)
	for _, dev := range []bool{false, true} {
		c := New(Config{Dir: dir, Env: []string{"GOWORK=off"}, Development: dev})
		compile := func() *Result {
			t.Helper()
			res, err := c.Compile(".")
			if err != nil {
				t.Fatal(err)
			}
			return res
		}
		res := compile()
		out := t.TempDir()
		writeResult(t, out, res)
		want, err := runIn(dir, "go", "run", ".")
		if err != nil {
			t.Fatal(err, want)
		}
		if got, err := runIn(out, "node", "main.js"); err != nil || got != want {
			t.Errorf("development %t: %v\n%s\nwant\n%s", dev, err, got, want)
		}

		// Without the module, there is an error where Go has none.
		if err := os.Remove(filepath.Join(out, "lazy.js")); err != nil {
			t.Fatal(err)
		}
		const missing = "nav\nnav\nnav\n0 true 5\nrecovered true\n"
		if got, _ := runIn(out, "node", "main.js"); !strings.HasPrefix(got, missing) {
			t.Errorf("development %t: got\n%s\nwant\n%s", dev, got, missing)
		}

		if got, want := fmt.Sprint(fileOf(t, res, "main.js").Imports), "[{errors.js errors false} {nav.js x/nav false} {polyfills.js  false} {lazy.js x/lazy true}]"; got != want {
			t.Errorf("imports are %s, want %s", got, want)
		}
		if len(res.Warnings) > 0 {
			t.Errorf("unexpected warnings %v", res.Warnings)
		}

		// Another package loads it.
		write("nav/nav.go", "package nav\n\nimport \"x/lazy\"\n\nfunc Go() int {\n\tfor range 3 {\n\t\tprintln(lazy.New().X)\n\t}\n\treturn 1\n}\n")
		res = compile()
		if got := Errors(res.Warnings).Error(); !strings.HasSuffix(got, "main.go:6:2: importing x/lazy dynamically has no effect, because it is already loaded by other imports: main → nav → lazy") {
			t.Errorf("got warnings %q", got)
		}

		// Now the package does not allow that.
		write("lazy/lazy.go", "//js:dynamic\n"+lazyPackage)
		if _, err := c.Compile("."); err == nil || !strings.HasSuffix(err.Error(), "nav.go:3:8: package lazy must be imported with //js:dynamic") {
			t.Errorf("got error %v", err)
		}
		write("nav/nav.go", files["nav/nav.go"])
		write("lazy/lazy.go", files["lazy/lazy.go"])
		if again := compile(); len(again.Warnings) > 0 || fileOf(t, again, "main.js").Code != fileOf(t, res, "main.js").Code {
			t.Error("the output is different after undoing the changes")
		}
	}
}

// TestDynamicFiles checks that a package's files agree on what is dynamic.
func TestDynamicFiles(t *testing.T) {
	dir, _ := dynamicProgram(t, map[string]string{
		"lazy/lazy.go": lazyPackage,
		"main.go":      "package main\n\nimport \"x/lazy\"\n\nfunc main() { println(lazy.Plain{}.X) }\n",
		"other.go":     "package main\n\n//js:dynamic\nimport \"x/lazy\"\n\n//js:dynamic\nimport \"strings\"\n\n//js:dynamic\nimport _ \"x/lazy\"\n\n//js:dynamic\nvar p lazy.Plain\n\nvar _ = strings.ToLower\n",
	})
	_, err := Compile(Config{Dir: dir, Env: []string{"GOWORK=off"}}, ".")
	want := `main.go:3:8: x/lazy must be imported with //js:dynamic here too, because another import in this package is
other.go:7:8: strings cannot be imported dynamically, because it is not compiled from a package of the program
other.go:10:8: a blank import cannot be dynamic, because nothing would load it
other.go:12:1: //js:dynamic has no effect here`
	if got := strings.ReplaceAll(fmt.Sprint(err), dir+"/", ""); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
