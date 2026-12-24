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
