package compiler

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestImport checks imports of JavaScript modules with meta.Import.
func TestImport(t *testing.T) {
	dir, _ := dynamicProgram(t, map[string]string{
		"main.go": `package main

import (
	"x/lib"

	"pkg.termer.net/esgo/meta"
)

const root = "./vendor/"

// default is a keyword in JavaScript.
var math = meta.Import(root + "math.js")

var _ = meta.Import("./vendor/effect.js")

var Math = math.Call("add", 1, 1).Int()

func main() {
	println(math.Get("two").Int(), Math)
	println(math.Call("default", 4).Int(), lib.Math.Call("add", 2, 3).Int(), lib.New.Get("two").Int())
	math := 1
	println(math)
}
`,
		"lib/lib.go": `package lib

import "pkg.termer.net/esgo/meta"

var Math = meta.Import("./vendor/math.js")

var New meta.Value = meta.Import("./vendor/math.js")

func Number() any { return Math.Get("Number") }
`,
	})
	for _, dev := range []bool{false, true} {
		res, err := Compile(Config{Dir: dir, Development: dev}, ".")
		if err != nil {
			t.Fatal(err)
		}
		out := t.TempDir()
		with := res.clone()
		with.Files = append(with.Files,
			File{Path: "vendor/math.js", Code: "export const two = 2\nexport function add(a, b) { return a + b }\nexport default (x) => x * x\n"},
			File{Path: "vendor/effect.js", Code: "console.log('loaded')\n"},
		)
		writeResult(t, out, with)
		got, err := exec.Command("node", filepath.Join(out, "main.js")).CombinedOutput()
		if want := "loaded\n2 2\n16 5 2\n1\n"; err != nil || string(got) != want {
			t.Errorf("development %t: got %s (%v), want %s", dev, got, err, want)
		}
		code := fileOf(t, res, "main.js").Code
		for _, want := range []string{`import * as math from "./vendor/math.js"`, `import "./vendor/effect.js"`} {
			if !strings.Contains(code, want+"\n") {
				t.Errorf("development %t: no %s in\n%s", dev, want, code)
			}
		}
		paths := ""
		for _, i := range fileOf(t, res, "main.js").Imports {
			paths += i.Path + " "
		}
		if want := "./vendor/math.js ./vendor/effect.js"; !strings.Contains(paths, want) {
			t.Errorf("imports are %s, want %s", paths, want)
		}
	}
}

func TestImportErrors(t *testing.T) {
	for _, test := range []struct{ code, want string }{
		{`var p = "/x.js"; var m = meta.Import(p)`, "the path in meta.Import must be a constant"},
		{`var m = meta.Import("")`, "the path in meta.Import is empty"},
		{`func f() { m := meta.Import("/x.js"); m.Call("f") }`, "meta.Import can only be the value of a package variable"},
		{`var m = meta.Import("/x.js").Get("default")`, "meta.Import can only be the value of a package variable"},
		{`var m any = meta.Import("/x.js")`, "a variable for meta.Import must have the type meta.Value"},
		{`var m = meta.Import("/x.js"); func f() { m = m.Get("x") }`, "m holds a module, so it cannot be changed"},
	} {
		dir, _ := dynamicProgram(t, map[string]string{"x.go": "package x\n\nimport \"pkg.termer.net/esgo/meta\"\n\n" + test.code + "\n"})
		if _, err := Compile(Config{Dir: dir}, "."); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: got error %v, want %s", test.code, err, test.want)
		}
	}
}

// TestSideEffectImport checks that a package that is only imported for its init
// function is loaded.
func TestSideEffectImport(t *testing.T) {
	dir, _ := dynamicProgram(t, map[string]string{
		"main.go":      "package main\n\nimport (\n\t_ \"x/plug\"\n\t\"x/reg\"\n)\n\nfunc main() { println(len(reg.Names)) }\n",
		"reg/reg.go":   "package reg\n\nvar Names []string\n\nfunc Add(s string) { Names = append(Names, s) }\n",
		"plug/plug.go": "package plug\n\nimport \"x/reg\"\n\nfunc init() { reg.Add(\"plug\") }\n",
	})
	for _, dev := range []bool{false, true} {
		res, err := Compile(Config{Dir: dir, Env: []string{"GOWORK=off"}, Development: dev}, ".")
		if err != nil {
			t.Fatal(err)
		}
		out := t.TempDir()
		writeResult(t, out, res)
		if got, err := runIn(out, "node", res.Entries[0]); err != nil || got != "1\n" {
			t.Errorf("development %t: %v\n%s", dev, err, got)
		}
	}
}
