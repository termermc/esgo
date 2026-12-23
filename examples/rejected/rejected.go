// Package rejected holds valid Go that esgo refuses to compile. The error goes
// in a want comment on the same line, as in Go's analysistest package.
package rejected

import (
	"slices"
	"time"

	//js:dynamic
	"pkg.termer.net/esgo/examples/rejected/lazy"
	"pkg.termer.net/esgo/examples/rejected/lazyonly" // want "package lazyonly must be imported with //js:dynamic"
	"pkg.termer.net/esgo/examples/rejected/other"
	"pkg.termer.net/esgo/meta"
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

var early = lazy.Count // want "lazy.Count can only be used in meta.Dyn or meta.MustDyn, because its package is imported dynamically"

func dynamicUses() {
	lazy.Small() // want "lazy.Small can only be used in meta.Dyn or meta.MustDyn, because its package is imported dynamically"
	p := lazy.Plain{X: lazy.Limit}
	p.Double() // want "lazy.Plain.Double can only be used in meta.Dyn or meta.MustDyn, because its package is imported dynamically"
	f := func() {}
	meta.MustDyn(f)       // want "meta.MustDyn needs a function literal, to know which packages to load"
	meta.MustDyn(func() { // want "this does not use any code of a package that is imported with //js:dynamic"
		println(lazy.Limit, p.X, lazyonly.X)
	})
}

//js:sync
func syncDyn() {
	meta.MustDyn(func() { lazy.Small() }) // want "sync function syncDyn calls async function meta.MustDyn"
}
