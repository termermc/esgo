package compiler

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// writeResult writes the generated files to dir, as ES modules.
func writeResult(t *testing.T, dir string, res *Result) {
	t.Helper()
	files := append([]File{{Path: "package.json", Code: `{"type":"module"}`}}, res.Files...)
	for _, f := range files {
		path := filepath.Join(dir, f.Path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(f.Code), 0o644); err != nil {
			t.Fatal(err)
		}
		writeMap(t, path, f.SourceMap)
	}
}

// TestRun compiles each program in testdata/run with Go and with esgo, and
// checks that both print the same thing.
func TestRun(t *testing.T) {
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
				res, err := Compile(Config{Development: dev, JSONv1: strings.HasSuffix(name, "v1")}, "./"+dir)
				if err != nil {
					t.Fatal(err)
				}
				out := t.TempDir()
				writeResult(t, out, res)
				got, err := exec.Command("node", filepath.Join(out, res.Entries[0])).CombinedOutput()
				if err != nil {
					t.Errorf("node (development %t): %v\n%s", dev, err, got)
				} else if string(got) != string(want) {
					t.Errorf("output differs (development %t)\n--- go\n%s--- js\n%s", dev, want, got)
				}
			}
		})
	}
}

// TestErrors checks that esgo reports exactly the errors in the want comments of
// testdata/errors and testdata/jserrors.
func TestErrors(t *testing.T) {
	for _, name := range []string{"errors", "jserrors", "subslices"} {
		src, err := os.ReadFile("testdata/" + name + "/errors.go")
		if err != nil {
			t.Fatal(err)
		}
		wants := map[int]string{}
		for i, line := range strings.Split(string(src), "\n") {
			if _, want, ok := strings.Cut(line, "// want \""); ok {
				wants[i+1] = strings.TrimSuffix(want, "\"")
			}
		}
		_, err = Compile(Config{}, "./testdata/"+name)
		var errs Errors
		if !errors.As(err, &errs) {
			t.Fatalf("got %v, want compile errors", err)
		}
		for _, e := range errs {
			if want := wants[e.Pos.Line]; e.Message != want {
				t.Errorf("%s\nwant %q", e, want)
			}
			delete(wants, e.Pos.Line)
		}
		for line, want := range wants {
			t.Errorf("%s/errors.go:%d: no error %q", name, line, want)
		}
	}
}

// TestOmitZero checks meta.OmitZero, and which calls it lets be inlined.
func TestOmitZero(t *testing.T) {
	const want = `empty   {}
literal a value,kind,on,count {"value":"","kind":"some","on":true,"count":2}
zero constant b  {}
null  value {"value":null}
variables  kind,count {"kind":"some"}
struct variable c value,kind,on,count {"count":3}
pointer d value,kind,on,count {"count":3}
call  count {"count":1}
order  count,kind {"count":3,"kind":"2"}
changed before  count,kind {"count":5,"kind":"changed"}
twice 8 8 8 5
undefined stays  a {}
object  a,b-c,some {"a":1,"b-c":6,"some":null}
empty object   {}
nil object   {}
computed key  k {"k":1}
proto true
map  m {"m":{"a":"b"}}
no map   {}
empty map  m {"m":{}}
map variable  m {"m":{"a":"b"}}
nil variable  m {}
map with key  m {"m":{"k":"b"}}
zero value true true
alone true a
`
	for _, cfg := range []Config{{}, {Development: true}, {Bundle: true}} {
		res, err := Compile(cfg, "./testdata/omitzero")
		if err != nil {
			t.Fatal(err)
		}
		out := t.TempDir()
		writeResult(t, out, res)
		got, err := exec.Command("node", filepath.Join(out, res.Entries[0])).CombinedOutput()
		if err != nil || string(got) != want {
			t.Errorf("%+v: %v\n%s\nwant\n%s", cfg, err, got, want)
		}
		if cfg.Bundle {
			continue
		}
		code := res.Files[slices.IndexFunc(res.Files, func(f File) bool { return f.Path == res.Entries[0] })].Code
		for _, line := range []string{
			`show("empty", "", {})`,
			`show("literal", "a", { value: "", kind: some, on: true, count: 2 })`,
			`show("zero constant", "b", {})`,
			`show("variables", "", { kind: k || undefined, count: n || undefined })`,
			`do$("pointer", r)`,
			`show("empty object", "", {})`,
			`show("nil object", "", {})`,
			`show("map", "", { m: { a: "b" } })`,
			`show("no map", "", {})`,
		} {
			if !strings.Contains(code, line+"\n") {
				t.Errorf("%+v: no %s in\n%s", cfg, line, code)
			}
		}
	}
}

// TestDevelopmentChecks runs a program that catches its own runtime errors. In
// development it must behave like native Go.
func TestDevelopmentChecks(t *testing.T) {
	want, err := exec.Command("go", "run", "./testdata/checks").CombinedOutput()
	if err != nil {
		t.Fatalf("go run: %v\n%s", err, want)
	}
	res, err := Compile(Config{Development: true}, "./testdata/checks")
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	writeResult(t, out, res)
	got, err := exec.Command("node", filepath.Join(out, "main.js")).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, got)
	}
	if string(got) != string(want) {
		t.Errorf("output differs\n--- go\n%s--- js\n%s", want, got)
	}
}

// TestLocked checks that locking a locked mutex panics instead of waiting.
func TestLocked(t *testing.T) {
	const locked, unlocked = "sync: already locked, and Lock cannot wait in JavaScript; use a channel to hold a lock while waiting\n", "sync: unlock of unlocked mutex\n"
	want := "while waiting " + locked + "after ok\n1\nread " + locked + "write " + locked +
		"write while reading " + locked + "read while reading ok\nread unlock " + unlocked + "write unlock " + unlocked + "unlock " + unlocked
	res, err := Compile(Config{}, "./testdata/locked")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeResult(t, dir, res)
	got, err := exec.Command("node", filepath.Join(dir, res.Entries[0])).CombinedOutput()
	if err != nil || string(got) != want {
		t.Errorf("%v\n--- got\n%s--- want\n%s", err, got, want)
	}
}

// TestDeterministic checks that compiling twice gives the same output.
func TestDeterministic(t *testing.T) {
	for _, dev := range []bool{false, true} {
		var first *Result
		for range 5 {
			res, err := Compile(Config{Development: dev}, "./testdata/run/library")
			if err != nil {
				t.Fatal(err)
			}
			if first == nil {
				first = res
			} else if !reflect.DeepEqual(res, first) {
				t.Fatal("output changed between compilations")
			}
		}
	}
}

// BenchmarkCompile measures a whole build, including loading packages.
func BenchmarkCompile(b *testing.B) {
	for b.Loop() {
		if _, err := Compile(Config{}, "./testdata/run/library"); err != nil {
			b.Fatal(err)
		}
	}
}

// TestJSArgs checks how values are passed to JavaScript. Only development builds
// find maps whose type is not known at compile time.
func TestJSArgs(t *testing.T) {
	const want = `nested a b
nested a b
deeper b
both a b
copies a a b
assigned c b
written a d
literal {"method":"GET","a-b":true,"in":{"x":[1,{"y":2}]}}
computed {"k":1}
proto true
variable {"a":1,"b":null}
nil {}
named {"a":"x"}
structs {"p":{"X":1}}
map true 1
nil map true
dynamic %[1]t
variadic %[1]t
in a slice %[1]t
in an object %[1]t
returned %[1]t
`
	for _, dev := range []bool{false, true} {
		res, err := Compile(Config{Development: dev}, "./testdata/jsargs")
		if err != nil {
			t.Fatal(err)
		}
		out := t.TempDir()
		writeResult(t, out, res)
		got, err := exec.Command("node", filepath.Join(out, "main.js")).CombinedOutput()
		if want := fmt.Sprintf(want, dev); err != nil || string(got) != want {
			t.Errorf("development %t: %v\n%s\nwant\n%s", dev, err, got, want)
		}
		main := res.Files[slices.IndexFunc(res.Files, func(f File) bool { return f.Path == "main.js" })].Code
		if literal := `{ method: "GET", "a-b": true, in: { x: [1, { y: 2 }] } }`; !strings.Contains(main, literal) {
			t.Errorf("development %t: no object literal in\n%s", dev, main)
		}
	}
}

// TestJSONv1 checks that encoding/json is an error unless it is allowed.
func TestJSONv1(t *testing.T) {
	_, err := Compile(Config{}, "./testdata/run/marshalv1")
	var errs Errors
	if !errors.As(err, &errs) || len(errs) != 1 || !strings.Contains(errs[0].Message, "encoding/json is not enabled; use encoding/json/v2") {
		t.Errorf("got %v", err)
	}

	// Go only calls such a method for some values.
	p := newProject(t)
	p.write("main.go", "package main\n\nimport \"encoding/json\"\n\ntype T int\n\nfunc (*T) MarshalJSON() ([]byte, error) { return nil, nil }\n\nfunc main() { _, _ = json.Marshal(T(1)) }\n")
	cfg := p.config(false)
	cfg.JSONv1 = true
	_, err = Compile(cfg, ".")
	if !errors.As(err, &errs) || len(errs) != 1 || !strings.Contains(errs[0].Message, "using encoding/json with MarshalJSON of a pointer") {
		t.Errorf("got %v", err)
	}
}
