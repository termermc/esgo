package compiler

import (
	"fmt"
	"strings"
	"testing"
)

// TestForbid checks what //js:forbid reports, which is the same in development.
func TestForbid(t *testing.T) {
	const db = `package db

//js:forbid uses the database password
func Connect() string { return "connected" }

func Load() string { return Connect() }

func Unused() string { return Connect() }

//js:forbid
const Secret = "secret"

const Full = "a " + Secret

//js:forbid server state
var State int

type Row struct{ N int }

//js:forbid only for the server
type Conn struct{ N int }

type Pool struct{ Conns []Conn }

type Shower interface{ Show() string }

type Page struct{ N int }

//js:forbid
func (p Page) Show() string { return "page" }

func (p Page) Other() string { return "other" }

//js:inline
func Tiny() string { return Connect() }
`
	tests := []struct{ name, body, want string }{
		{"unused", `println("ok")`, ""},
		{"function", `println(db.Load())`, "db/db.go:6:29: db.Connect must not be in the output: uses the database password\n  main → db.Load → db.Connect"},
		{"direct", `println(db.Connect())`, "main.go:14:13: db.Connect must not be in the output: uses the database password\n  main → db.Connect"},
		{"value", `f := db.Connect; _ = f`, "main.go:14:10: db.Connect must not be in the output: uses the database password\n  main → db.Connect"},
		{"inlined", `println(db.Tiny())`, "db/db.go:35:29: db.Connect must not be in the output: uses the database password\n  main → db.Tiny → db.Connect"},
		{"guarded", `if runtime.GOOS != "js" { println(db.Load(), db.Secret, db.State) }`, ""},
		{"guard is wrong", `if runtime.GOOS == "js" { println(db.Load()) }`, "db/db.go:6:29: db.Connect must not be in the output: uses the database password\n  main → db.Load → db.Connect"},
		{"constant", `println(db.Full)`, "db/db.go:13:21: db.Secret must not be in the output\n  main → db.Full → db.Secret"},
		{"variable", `println(db.State)`, "main.go:14:13: db.State must not be in the output: server state\n  main → db.State"},
		{"type", `p := db.Pool{}; println(len(p.Conns))`, "db/db.go:23:27: db.Conn must not be in the output: only for the server\n  main → db.Pool → db.Conn"},
		{"method", `var s db.Shower = db.Page{}; println(s.Show())`, "db/db.go:30:15: db.Page.Show must not be in the output\n  db.Page.Show (called through an interface)"},
		{"other method", `println(db.Page{}.Other())`, ""},
		{"line before", "//js:forbid not here\n\tprintln(1)", "main.go:15:2: this must not be in the output: not here\n  main"},
		{"same line", "println(1)\n\tprintln(2) //js:forbid\n\tprintln(3)", "main.go:15:2: this must not be in the output\n  main"},
		{"last line", "println(\n\t\t1,\n\t) //js:forbid", "main.go:14:2: this must not be in the output\n  main"},
		{"block", "for {\n\t\tif server { //js:forbid why\n\t\t\tprintln(1)\n\t\t}\n\t\tbreak\n\t}", ""},
		{"kept block", "//js:forbid why\n\tif !server {\n\t\tprintln(1)\n\t}", "main.go:16:3: this must not be in the output: why\n  main"},
		{"case", "switch runtime.GOOS {\n\tcase \"js\": //js:forbid why\n\t\tprintln(1)\n\t}", "main.go:16:3: this must not be in the output: why\n  main"},
		{"other case", "switch runtime.GOOS {\n\tcase \"linux\": //js:forbid why\n\t\tprintln(1)\n\t}", ""},
		{"after return", "return\n\t//js:forbid\n\tprintln(1)", ""},
		{"unused function", "}\n\nfunc other() {\n\tprintln(1) //js:forbid", ""},
		{"closure", "f := func() {\n\t\tprintln(1) //js:forbid\n\t}\n\tf()", "main.go:15:3: this must not be in the output\n  main"},
		{"init", "}\n\nfunc init() {\n\tprintln(db.State)", "main.go:17:13: db.State must not be in the output: server state\n  init → db.State"},
		{"variable initializer", "}\n\nvar _ = func() int { println(db.State); return 1 }()\n\nfunc other() {", "main.go:16:33: db.State must not be in the output: server state\n  _ → db.State"},
		{"no effect", "println(1)\n\n\t//js:forbid\n\n\tprintln(2)", "main.go:16:2: //js:forbid has no effect here"},
		{"interface method", "type i interface {\n\t\t//js:forbid\n\t\tF()\n\t}", "main.go:15:3: //js:forbid has no effect here"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			p := newProject(t)
			p.write("db/db.go", db)
			p.write("main.go", "package main\n\nimport (\n\t\"runtime\"\n\n\t\"example.com/x/db\"\n)\n\nconst server = runtime.GOOS != \"js\"\n\nvar _ db.Row\n\nfunc main() {\n\t"+test.body+"\n}\n")
			for _, dev := range []bool{false, true} {
				_, err := Compile(p.config(dev), ".")
				got := ""
				if err != nil {
					got = strings.ReplaceAll(err.Error(), p.dir+"/", "")
				}
				if got != test.want {
					t.Errorf("development %t\n--- got\n%s\n--- want\n%s", dev, got, test.want)
				}
			}
		})
	}
}

// TestForbidExported checks functions of a package that JavaScript can import.
func TestForbidExported(t *testing.T) {
	p := newProject(t)
	p.write("a.go", "package a\n\n//js:forbid\nfunc F() {}\n\n//js:forbid\nfunc g() {}\n")
	want := p.dir + "/a.go:4:6: a.F must not be in the output"
	if _, err := Compile(p.config(false), "."); fmt.Sprint(err) != want {
		t.Errorf("got %v, want %s", err, want)
	}
}

// TestIncrementalForbid changes whether a function is forbidden, and used.
func TestIncrementalForbid(t *testing.T) {
	for _, dev := range []bool{false, true} {
		p := newProject(t)
		p.write("b/b.go", "package b\n\nimport \"example.com/x/a\"\n\nfunc G() { a.F() }\n")
		main := func(call string) string {
			return "package main\n\nimport \"example.com/x/b\"\n\nvar _ = b.G\n\nfunc main() { " + call + " }\n"
		}
		c := New(p.config(dev))
		for _, step := range []struct {
			comment, call string
			fails         bool
		}{
			{"", "b.G()", false}, {"//js:forbid\n", "b.G()", true}, {"//js:forbid other\n", "b.G()", true},
			{"//js:forbid other\n", "", false}, {"//js:forbid other\n", "b.G()", true}, {"", "b.G()", false},
		} {
			p.write("a/a.go", "package a\n\n"+step.comment+"func F() { println(1) }\n")
			p.write("main.go", main(step.call))
			if _, err := p.same(c, dev, "."); (err != nil) != step.fails {
				t.Errorf("%+v (development %t): got %v", step, dev, err)
			}
		}
	}
}
