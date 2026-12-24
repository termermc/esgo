package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pkg.termer.net/kwy"
	"pkg.termer.net/kwy/css"
)

// TestMistakes checks the errors for components that cannot be islands.
func TestMistakes(t *testing.T) {
	t.Setenv("GOWORK", "off")
	kwyDir, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	const styled = `var x = css.Class("x", "color: red"); func Box(h *kwy.Handle[P]) kwy.Render { return func() kwy.Node { return kwy.P(kwy.Class(x)) } }; var n = kwy.Island(Box, P{})`
	for name, test := range map[string]struct{ code, want string }{
		"style that is not constant": {`var c = "red"; ` + strings.Replace(styled, `"color: red"`, `"color: "+c`, 1), "a.go:6:24: this must be a constant"},
		"style in a function":        {styled + `; func f() string { return css.Class("y", "") }`, "outside of functions"},
		"style in a closure":         {styled + `; var y = func() string { return css.Class("y", "") }`, "outside of functions"},
		"style for the browser":      {styled + "; FILE //go:build js; ; package test; import \"pkg.termer.net/kwy/css\"; var y = css.Class(\"y\", \"\")", "b.go: this file is only for the browser"},
		"variable":                   {`var Box = func(h *kwy.Handle[P]) kwy.Render { return nil }; var n = kwy.Island(Box, P{})`, "must be a function declared in a package"},
		"unexported":                 {`func box(h *kwy.Handle[P]) kwy.Render { return nil }; var n = kwy.Island(box, P{})`, "must be exported"},
		"generic":                    {`func Box[T any](h *kwy.Handle[T]) kwy.Render { return nil }; var n = kwy.Island(Box[P], P{})`, "without type parameters"},
		"props":                      {`type Q struct{ F func() }; func Box(h *kwy.Handle[Q]) kwy.Render { return nil }; var n = kwy.Island(Box, Q{})`, "func()"},
		"native":                     {`func Box(h *kwy.Handle[P]) kwy.Render { return func() kwy.Node { return kwy.Text(os.Getenv("X")) } }; var n = kwy.Island(Box, P{})`, "os"},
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
			if strings.Contains(test.code, "css.") {
				imports += "import \"pkg.termer.net/kwy/css\"\n"
			}
			code, other, ok := strings.Cut(strings.ReplaceAll(test.code, "; ", "\n"), "FILE ")
			write("a.go", "package test\n"+imports+"type P struct{}\n"+code)
			if ok {
				write("b.go", other)
			}
			_, err = Assets(Config{Dir: dir, Out: "out", Packages: []string{"."}})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("got %v, want %s", err, test.want)
			}
		})
	}
}

// TestMissingStyles builds an app for the browser with a program that does not have its
// styles.
func TestMissingStyles(t *testing.T) {
	assets, err := Assets(Config{Dir: "..", Out: t.TempDir(), Browser: "./examples/styles/browser"})
	if err != nil {
		t.Fatal(err)
	}
	err = Shell(filepath.Join(t.TempDir(), "index.html"), &kwy.App{}, assets, kwy.Node{})
	if err == nil || !strings.Contains(err.Error(), "the styles of package pkg.termer.net/kwy/examples/styles/client are missing") {
		t.Errorf("got %v", err)
	}
}

func TestLiveStyles(t *testing.T) {
	const start = "package a\n\nimport \"pkg.termer.net/kwy/css\"\n\nvar sheet = css.New(\"s\")\nvar a = sheet.Class(\"a\", \"x: 1\")\nvar _ = css.Raw(`b { x: 1 }`)\nvar _ = css.Raw(`c { x: 1 }`)\nvar d = css.Class(\"d\", \"x: \" + one)\nconst one = \"1\"\n"
	rules := []css.Rule{
		{Sheet: "s", Kind: css.KindSheet, Name: "s"}, {Sheet: "s", Kind: css.KindClass, Name: "a", Body: "x: 1"},
		{Sheet: "styles", Kind: css.KindRaw, Body: "b { x: 1 }"}, {Sheet: "styles", Kind: css.KindRaw, Body: "c { x: 1 }"},
		{Sheet: "styles", Kind: css.KindClass, Name: "d", Body: "x: 1"},
	}
	for _, test := range []struct {
		name   string
		edits  []string // old and new text
		code   bool     // whether the last one changes more than CSS
		styles string   // of s and styles
		err    string
	}{
		{"nothing", nil, false, ".a { x: 1 }\n|b { x: 1 }\nc { x: 1 }\n.d { x: 1 }\n", ""},
		{"class", []string{"x: 1", "x: 2"}, false, ".a { x: 2 }\n|b { x: 1 }\nc { x: 1 }\n.d { x: 1 }\n", ""},
		{"rules without a name", []string{"b { x: 1", "b { x: 2", "c { x: 1", "e { x: 3", "b { x: 2", "b { x: 4"}, false, ".a { x: 1 }\n|b { x: 4 }\ne { x: 3 }\n.d { x: 1 }\n", ""},
		{"constant", []string{"one = \"1\"", "one = \"2\""}, true, ".a { x: 1 }\n|b { x: 1 }\nc { x: 1 }\n.d { x: 1 }\n", ""},
		{"code", []string{"const one", "func f() {}\nconst one"}, true, ".a { x: 1 }\n|b { x: 1 }\nc { x: 1 }\n.d { x: 1 }\n", ""},
		{"new class", []string{"const one", "var e = sheet.Class(\"e\", \"x: 5\")\nconst one"}, true, ".a { x: 1 }\n.e { x: 5 }\n|b { x: 1 }\nc { x: 1 }\n.d { x: 1 }\n", ""},
		{"mistake", []string{"x: 1\"", "x: 2\"", "x: 2\"", "x: 3 }\""}, false, ".a { x: 2 }\n|b { x: 1 }\nc { x: 1 }\n.d { x: 1 }\n", "a.go:6: css: a: there is a } without a {"},
		{"syntax error", []string{"x: 1\"", "x: 2"}, true, ".a { x: 1 }\n|b { x: 1 }\nc { x: 1 }\n.d { x: 1 }\n", ""},
		{"other method", []string{"const one", "var e = other.Class(\"e\", \"1\")\nconst one", "\"1\")", "\"2\")"}, true, ".a { x: 1 }\n|b { x: 1 }\nc { x: 1 }\n.d { x: 1 }\n", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			file := func(text string) map[string]*watchedFile {
				return map[string]*watchedFile{"a.go": {styles: &styleSource{file: "a.go", text: text}}}
			}
			text := start
			var l liveStyles
			l.see(file(text), nil)
			l.follow(rules, l.source())
			var others []string
			for i := 0; i < len(test.edits); i += 2 {
				if !strings.Contains(text, test.edits[i]) {
					t.Fatalf("no %s", test.edits[i])
				}
				text = strings.Replace(text, test.edits[i], test.edits[i+1], 1)
				others = l.see(file(text), []string{"a.go"})
			}
			if (len(others) > 0) != test.code {
				t.Errorf("files with other changes: %q", others)
			}
			if got := l.text("s") + "|" + l.text("styles"); got != test.styles {
				t.Errorf("got\n%s\nwant\n%s", got, test.styles)
			}
			if _, errs := l.status(); strings.Join(errs, "\n") != test.err {
				t.Errorf("got errors %q", errs)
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
