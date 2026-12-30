// Package compiler compiles Go packages to JavaScript modules.
package compiler

import (
	"cmp"
	"fmt"
	"go/token"
	"math"
	"slices"
	"strconv"
	"strings"
)

// DefaultPolyfills is where esgo's polyfills are, unless Config.Polyfills has another path.
const DefaultPolyfills = "polyfills.js"

// Config controls a compilation.
type Config struct {
	// Dir is the directory to resolve package patterns in.
	Dir string
	// Env holds extra environment variables for the go command.
	Env []string
	// Tags holds extra build tags. js and esgo are always set.
	Tags []string
	// JSONv1 allows encoding/json. It is an error otherwise, since encoding/json/v2 is smaller
	// and closer to JavaScript, and using both adds code for each to the output.
	JSONv1 bool
	// Development adds runtime checks, and keeps code that is not used. The modules also
	// have a form that tools can rely on to change a program while it runs:
	//
	//   - Functions, and methods whose code is separate, are function declarations, so code
	//     in their module can assign to them. Other modules only use them through an import.
	//   - A Go package is imported as a namespace, and polyfills by name.
	//   - Classes have no static members, and their constructor only depends on Decl.Type
	//     and on the types in it.
	//   - The module of a main package has an InitDecl with the name main, which calls it.
	//   - The polyfill module always has all polyfills.
	Development bool
	// SourceMaps adds source maps to the output.
	SourceMaps bool
	// Bundle puts all packages in as few files as possible, with short names and no
	// unneeded characters. What only dynamic imports need is in separate files.
	// File names contain a hash of everything that loading them can lead to, so they
	// can be cached forever; find them with Result.Entries and File.Packages.
	Bundle bool
	// External maps package paths to module URLs. These packages are imported
	// from there instead of being compiled.
	External map[string]string
	// Polyfills is the path of the module with esgo's polyfills, relative to the output
	// directory. The default is DefaultPolyfills. Bundles do not have it.
	Polyfills string
	// Output, if set, can change the Code and SourceMap of each module before
	// Compile returns it. It is only called for modules that are new or changed,
	// so its result must only depend on the File. It must not change Decls. The hashes
	// in the file names of a bundle do not include its changes.
	Output func(*File) error
}

// Result is the output of a compilation.
type Result struct {
	// Files holds the generated modules, sorted by path.
	Files []File
	// Entries holds the path of each requested package's module.
	Entries []string
	// Warnings holds problems that do not stop the program from working.
	Warnings []Diagnostic
}

// File is a generated JavaScript module.
type File struct {
	// Path is relative to the output directory.
	Path string
	// Package is the import path of the Go package it came from. It is empty for
	// the polyfill file.
	Package string
	// Packages lists the packages in a file of a bundle. Package is then the one
	// that the file is for, or empty if several files share this one.
	Packages []string
	Code     string
	// SourceMap is a source map in JSON, or empty. The code refers to it by the
	// module's file name with .map added.
	SourceMap string
	// Imports lists the modules that this one imports. Loading it also loads those
	// that are not dynamic.
	Imports []Import
	// Decls lists the parts of the module in order, followed by types that have no
	// code. It must not be changed. Bundles do not have it.
	Decls []Decl
}

// Import is an import of another module.
type Import struct {
	// Path is the Path of a File, a URL from Config.External, or the argument of
	// meta.Import.
	Path string
	// Package is the Go package's import path. It is empty for the polyfill file and
	// for meta.Import.
	Package string
	// Dynamic is set if the module is only loaded when meta.Dyn needs it.
	Dynamic bool
}

// Diagnostic is a problem in the source code.
type Diagnostic struct {
	Pos     token.Position
	Message string
}

func (d Diagnostic) String() string {
	if d.Pos.Filename == "" {
		return d.Message
	}
	return fmt.Sprintf("%s: %s", d.Pos, d.Message)
}

// Errors is returned when the source code has problems.
type Errors []Diagnostic

func (e Errors) Error() string {
	lines := make([]string, len(e))
	for i, d := range e {
		lines[i] = d.String()
	}
	return strings.Join(lines, "\n")
}

// Compile compiles the packages matching patterns, and what they import. If the
// source code has problems, the error is of type Errors. To compile repeatedly,
// use a Compiler.
func Compile(cfg Config, patterns ...string) (*Result, error) {
	return New(cfg).Compile(patterns...)
}

func sortDiags(diags []Diagnostic) Errors {
	slices.SortStableFunc(diags, func(a, b Diagnostic) int {
		return cmp.Or(cmp.Compare(a.Pos.Filename, b.Pos.Filename), cmp.Compare(a.Pos.Line, b.Pos.Line), cmp.Compare(a.Pos.Column, b.Pos.Column))
	})
	return slices.Compact(diags)
}

func formatFloat(f float64) string {
	if a := math.Abs(f); a == 0 || a >= 1e-6 && a < 1e21 {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}
