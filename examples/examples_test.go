package examples

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"pkg.termer.net/esgo/compiler"
)

// TestDiscrete runs each example as native Go and runs its expected JavaScript,
// and checks that both print the same thing.
func TestDiscrete(t *testing.T) {
	bin := t.TempDir()
	if out, err := exec.Command("go", "build", "-o", bin, "./discrete/...").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	dirs, err := filepath.Glob("discrete/*")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range dirs {
		name := filepath.Base(dir)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := os.Stat(filepath.Join(bin, name)); err != nil {
				t.Skip("browser only")
			}
			native, err := exec.Command(filepath.Join(bin, name)).CombinedOutput()
			if err != nil {
				t.Fatalf("go: %v\n%s", err, native)
			}
			script, err := exec.Command("node", filepath.Join(dir, "expected/main.js")).CombinedOutput()
			if err != nil {
				t.Fatalf("node: %v\n%s", err, script)
			}
			if string(native) != string(script) {
				t.Errorf("output differs\n--- go\n%s--- js\n%s", native, script)
			}
		})
	}
}

// diff describes the first line where two files differ, ignoring lines that are
// only a comment, since esgo does not output comments.
func diff(want, got string) string {
	lines := func(s string) []string {
		return slices.DeleteFunc(strings.Split(s, "\n"), func(l string) bool {
			return strings.HasPrefix(strings.TrimSpace(l), "//")
		})
	}
	w, g := lines(want), lines(got)
	for i := range max(len(w), len(g)) {
		var a, b string
		if i < len(w) {
			a = w[i]
		}
		if i < len(g) {
			b = g[i]
		}
		if a != b || i >= len(w) || i >= len(g) {
			return "want: " + a + "\n got: " + b
		}
	}
	return ""
}

func compile(t *testing.T, dir string, dev bool) *compiler.Result {
	t.Helper()
	res, err := compiler.Compile(compiler.Config{Development: dev}, "./"+dir)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestCompile checks that esgo produces exactly the expected JavaScript.
func TestCompile(t *testing.T) {
	var dirs []string
	for _, pattern := range []string{"discrete/*", "components/*", "development/*"} {
		matches, err := filepath.Glob(pattern + "/expected")
		if err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, matches...)
	}
	for _, expected := range dirs {
		dir := filepath.Dir(expected)
		t.Run(dir, func(t *testing.T) {
			t.Parallel()
			got := map[string]string{}
			for _, f := range compile(t, dir, strings.HasPrefix(dir, "development/")).Files {
				got[f.Path] = f.Code
			}
			err := filepath.WalkDir(expected, func(path string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				want, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				name, _ := filepath.Rel(expected, path)
				name = filepath.ToSlash(name)
				code, ok := got[name]
				if !ok {
					t.Errorf("%s was not generated", name)
				} else if d := diff(string(want), code); d != "" {
					t.Errorf("%s differs\n%s", name, d)
				}
				delete(got, name)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(dir, "components/") {
				return // the rest is the ui package and what it needs
			}
			for name, code := range got {
				t.Errorf("unexpected file %s\n%s", name, code)
			}
		})
	}
}

// TestDevelopment runs development builds of the discrete examples, and checks
// that they print the same as production builds.
func TestDevelopment(t *testing.T) {
	dirs, err := filepath.Glob("discrete/*")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range dirs {
		if dir == "discrete/dom" {
			continue // browser only
		}
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			out := t.TempDir()
			write(t, filepath.Join(out, "package.json"), `{"type":"module"}`)
			for _, f := range compile(t, dir, true).Files {
				write(t, filepath.Join(out, f.Path), f.Code)
			}
			got, err := exec.Command("node", filepath.Join(out, "main.js")).CombinedOutput()
			if err != nil {
				t.Fatalf("node: %v\n%s", err, got)
			}
			want, err := exec.Command("node", filepath.Join(dir, "expected/main.js")).CombinedOutput()
			if err != nil {
				t.Fatalf("node: %v\n%s", err, want)
			}
			if string(got) != string(want) {
				t.Errorf("output differs\n--- development\n%s--- expected\n%s", got, want)
			}
		})
	}
}

// TestRejected checks that esgo reports exactly the errors in want comments.
func TestRejected(t *testing.T) {
	src, err := os.ReadFile("rejected/rejected.go")
	if err != nil {
		t.Fatal(err)
	}
	wants := map[int]*regexp.Regexp{}
	for i, line := range strings.Split(string(src), "\n") {
		if _, want, ok := strings.Cut(line, "// want \""); ok {
			wants[i+1] = regexp.MustCompile("^(?:" + strings.TrimSuffix(want, "\"") + ")$")
		}
	}
	_, err = compiler.Compile(compiler.Config{}, "./rejected")
	var errs compiler.Errors
	if !errors.As(err, &errs) {
		t.Fatalf("got %v, want compile errors", err)
	}
	for _, e := range errs {
		want := wants[e.Pos.Line]
		if want == nil || !want.MatchString(e.Message) {
			t.Errorf("unexpected error: %s", e)
		}
		delete(wants, e.Pos.Line)
	}
	for line, want := range wants {
		t.Errorf("rejected.go:%d: no error matching %s", line, want)
	}
}
