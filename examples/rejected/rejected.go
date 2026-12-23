// Package rejected holds valid Go that esgo refuses to compile. The error goes
// in a want comment on the same line, as in Go's analysistest package.
package rejected

import (
	"slices"
	"time"

	"pkg.termer.net/esgo/examples/rejected/other"
)

type User struct{ Name string }

type Point struct{ X, Y int }

func subsliceWrites(a []int) {
	b := a[1:3]
	b[0] = 9       // want "write through subslice b; use slices.Clone"
	slices.Sort(b) // want "slices.Sort writes to subslice b; use slices.Clone"
}

func nilSlice(s []int) bool {
	return s == nil // want "cannot compare slice to nil; use len\(s\) == 0"
}

func otherPackage() *int {
	other.Count = 5        // want "cannot modify variable of package other"
	other.Types["a"] = "b" // want "cannot modify variable of package other"
	return &other.Count    // want "cannot take address of variable of package other"
}

func typeChecks(v any) string {
	if u, ok := v.(User); ok { // want "User does not support type checks; add //js:typed"
		return u.Name
	}
	switch v.(type) {
	case int: // want "cannot check for numeric type int"
		return "int"
	case string:
		return "string"
	}
	return ""
}

func structKeys() map[Point]bool { // want "struct Point cannot be a map key"
	return nil
}

//js:sync
func syncOnly() {
	time.Sleep(time.Second) // want "sync function syncOnly calls async function time.Sleep"
}

//js:snyc // want "unknown directive //js:snyc"
func typo() {}
