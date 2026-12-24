package build

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestAllowEval(t *testing.T) {
	for in, want := range map[string]string{
		"script-src 'self'":                       "script-src 'self' 'unsafe-eval'",
		"default-src 'self'; img-src *":           "default-src 'self'; img-src *; script-src 'self' 'unsafe-eval'",
		"default-src 'none'; script-src 'none'":   "default-src 'none'; script-src 'unsafe-eval'",
		"script-src 'unsafe-eval' a.test":         "script-src a.test 'unsafe-eval'",
		"img-src 'self'":                          "img-src 'self'",
		"script-src 'self', default-src https://": "script-src 'self' 'unsafe-eval', default-src https://; script-src https:// 'unsafe-eval'",
	} {
		if got := allowEval(in); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

func TestBuildErrors(t *testing.T) {
	out := "# a/b\nb/x.go:1:2: wrong\n\tmore\n# c\n/abs/y.go:3:4: bad\n"
	want := []string{"/dir/b/x.go:1:2: wrong\n\tmore", "/abs/y.go:3:4: bad"}
	if got := buildErrors("/dir", out, nil); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	if got := buildErrors("/dir", "", errors.New("exit")); !slices.Equal(got, []string{"exit"}) {
		t.Errorf("got %q", got)
	}
}

func TestWatcher(t *testing.T) {
	t.Setenv("GOWORK", "off")
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		name = filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module test\n")
	write("a.go", "package test\n//go:embed static/*.css\nvar x string\n")
	write("static/a.css", "a")
	w := newWatcher(dir)
	w.scan()
	step := func(name string, want changes) {
		t.Helper()
		got := w.scan()
		if got.any != (len(got.files) > 0) {
			t.Errorf("%s: changed files: %q", name, got.files)
		}
		got.files = nil
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}
	step("nothing", changes{})
	write("static/a.css", "ab")
	step("embedded file", changes{any: true})
	write("static/b.css", "b")
	step("new embedded file", changes{any: true})
	write("static/c.txt", "c")
	write("a_test.go", "package test\n")
	write(".kwy/x/x.go", "package x\n")
	write("node_modules/x/x.go", "package x\n")
	write("other/go.mod", "module other\n")
	write("other/x.go", "package other\n")
	step("other files", changes{})
	write("sub/b.go", "package sub\n")
	step("new directory", changes{any: true})
	write("sub/b.go", "package sub\nvar _ = kwy.Island(ui.A, ui.P{})\n")
	step("new island", changes{any: true, islands: true})
	write("sub/b.go", "package sub\nvar _ = kwy.Island(ui.A, ui.P{N: 1})\n")
	step("other props", changes{any: true})
	if err := os.RemoveAll(filepath.Join(dir, "sub")); err != nil {
		t.Fatal(err)
	}
	step("removed", changes{any: true, islands: true, removed: true})
}
