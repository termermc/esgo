package compiler

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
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
				res, err := Compile(Config{Development: dev}, "./"+dir)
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
// testdata/errors.
func TestErrors(t *testing.T) {
	src, err := os.ReadFile("testdata/errors/errors.go")
	if err != nil {
		t.Fatal(err)
	}
	wants := map[int]string{}
	for i, line := range strings.Split(string(src), "\n") {
		if _, want, ok := strings.Cut(line, "// want \""); ok {
			wants[i+1] = strings.TrimSuffix(want, "\"")
		}
	}
	_, err = Compile(Config{}, "./testdata/errors")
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
		t.Errorf("errors.go:%d: no error %q", line, want)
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
