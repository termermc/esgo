package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMistakes checks the errors for components that cannot be islands.
func TestMistakes(t *testing.T) {
	t.Setenv("GOWORK", "off")
	kwyDir, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct{ code, want string }{
		"variable":   {`var Box = func(h *kwy.Handle[P]) kwy.Render { return nil }; var n = kwy.Island(Box, P{})`, "must be a function declared in a package"},
		"unexported": {`func box(h *kwy.Handle[P]) kwy.Render { return nil }; var n = kwy.Island(box, P{})`, "must be exported"},
		"generic":    {`func Box[T any](h *kwy.Handle[T]) kwy.Render { return nil }; var n = kwy.Island(Box[P], P{})`, "without type parameters"},
		"props":      {`type Q struct{ F func() }; func Box(h *kwy.Handle[Q]) kwy.Render { return nil }; var n = kwy.Island(Box, Q{})`, "func()"},
		"native":     {`func Box(h *kwy.Handle[P]) kwy.Render { return func() kwy.Node { return kwy.Text(os.Getenv("X")) } }; var n = kwy.Island(Box, P{})`, "os"},
	} {
		t.Run(name, func(t *testing.T) {

			dir := t.TempDir()
			write := func(name, text string) {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			mod, err := os.ReadFile(filepath.Join(kwyDir, "go.mod"))
			if err != nil {
				t.Fatal(err)
			}
			text := strings.Replace(string(mod), "module pkg.termer.net/kwy", "module test", 1)
			text = strings.ReplaceAll(text, "=> ../", "=> "+filepath.Dir(kwyDir)+"/")
			write("go.mod", text+"\nrequire pkg.termer.net/kwy v0.0.0\nreplace pkg.termer.net/kwy => "+kwyDir+"\n")
			sum, _ := os.ReadFile(filepath.Join(kwyDir, "go.sum"))
			write("go.sum", string(sum))
			imports := "import \"pkg.termer.net/kwy\"\n"
			if strings.Contains(test.code, "os.") {
				imports += "import \"os\"\n"
			}
			write("a.go", "package test\n"+imports+"type P struct{}\n"+strings.ReplaceAll(test.code, "; ", "\n"))
			_, err = Assets(Config{Dir: dir, Out: "out", Packages: []string{"."}})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %v, want %s", err, test.want)
			}
		})
	}
}

// TestPath checks that a build never removes files that are not its own.
func TestPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "logo.png"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"/": "cannot be", "/..": "cannot be", "/a b": "cannot be",
		"/" + filepath.Base(dir): "logo.png is not from a build",
	} {
		_, err := Assets(Config{Dir: "..", Out: filepath.Dir(dir), Path: path})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "logo.png")); err != nil {
		t.Error(err)
	}
}
