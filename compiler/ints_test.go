package compiler

import (
	"strings"
	"testing"
)

// TestIntegerChecks checks that development builds panic when JavaScript's
// operators would give a different result than Go's.
func TestIntegerChecks(t *testing.T) {
	for _, test := range []struct{ name, body, want string }{
		{"int", "x := 1 << 20; for range 15 { x *= 2 }; println(x | 1)", "does not fit in 32 bits"},
		{"uint", "x := uint(1); for range 35 { x *= 2 }; println(x & 1)", "does not fit in 32 bits"},
		{"shift", "x, n := 1, 40; println(x << n)", "does not fit in 32 bits"},
		{"uint64", "x := uint64(3); n := 60; println(x << n | 1)", "over 53 bits"},
		{"byte", `s := "x→"; list := []byte{}; for i := range 2 { list = append(list, s[i]) }; println(len(list))`, "does not fit in a byte"},
		{"fits", "x, y, z := 1<<30, uint32(1<<31), uint64(1<<50); println(x|1, y|1, z|1, y*3, y<<1)", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			dir, _ := dynamicProgram(t, map[string]string{"main.go": "package main\n\nfunc main() { " + test.body + " }\n"})
			res, err := Compile(Config{Dir: dir, Env: []string{"GOWORK=off"}, Development: true}, ".")
			if err != nil {
				t.Fatal(err)
			}
			out := t.TempDir()
			writeResult(t, out, res)
			got, err := runIn(out, "node", "main.js")
			if test.want != "" {
				if err == nil || !strings.Contains(got, test.want) {
					t.Errorf("got %v\n%s\nwant a panic with %q", err, got, test.want)
				}
			} else if err != nil || got != "1073741825 2147483649 1125899906842625 2147483648 0\n" {
				t.Errorf("%v\n%s", err, got)
			}
		})
	}
}

// TestDecodedIntegers checks that integers from outside cannot be anything else, and that
// only development builds report those that lose digits.
func TestDecodedIntegers(t *testing.T) {
	p := newProject(t)
	p.write("main.go", `package main

import (
	"encoding/json/v2"
	"syscall/js"
)

type row struct{ Name string }

func index(v js.Value) (failed bool) {
	defer func() { failed = recover() != nil }()
	rows := []row{{"a"}}
	rows[v.Int()].Name = "changed"
	return false
}

func main() {
	var n int64
	println(json.Unmarshal([]byte("9007199254740991"), &n) == nil, json.Unmarshal([]byte("9007199254740993"), &n) == nil)
	println(index(js.ValueOf(0)), index(js.ValueOf("__proto__")), index(js.Null()))
	println(js.ValueOf(-1.5).Int(), js.Global().Get("Array").Get("prototype").Get("Name").IsUndefined())
}
`)
	for _, dev := range []bool{false, true} {
		res, err := Compile(p.config(dev), ".")
		if err != nil {
			t.Fatal(err)
		}
		out := t.TempDir()
		writeResult(t, out, res)
		got, err := runIn(out, "node", "main.js")
		want := "true true\nfalse true true\n-1 true\n"
		if dev {
			want = strings.Replace(want, "true true", "true false", 1)
		}
		if err != nil || got != want {
			t.Errorf("development %t: %v\n%s\nwant\n%s", dev, err, got, want)
		}
	}
}
