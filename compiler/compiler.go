// Package compiler compiles Go packages to JavaScript modules.
package compiler

import (
	"cmp"
	"fmt"
	"go/token"
	"math"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
)

// Config controls a compilation.
type Config struct {
	// Dir is the directory to resolve package patterns in.
	Dir string
	// Env holds extra environment variables for the go command.
	Env []string
	// Tags holds extra build tags. js and esgo are always set.
	Tags []string
	// Development adds runtime checks, and keeps code that is not used.
	Development bool
	// External maps package paths to module URLs. These packages are imported
	// from there instead of being compiled.
	External map[string]string
}

// Result is the output of a compilation.
type Result struct {
	// Files holds the generated modules, sorted by path.
	Files []File
	// Entries holds the path of each requested package's module.
	Entries []string
}

// File is a generated JavaScript module.
type File struct {
	// Path is relative to the output directory.
	Path string
	// Package is the import path of the Go package it came from. It is empty for
	// the polyfill file.
	Package string
	Code    string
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
// source code has problems, the error is of type Errors.
func Compile(cfg Config, patterns ...string) (res *Result, err error) {
	// A bug here should not stop a program that embeds the compiler.
	defer func() {
		if r := recover(); r != nil {
			res, err = nil, fmt.Errorf("esgo: internal error: %v\n%s", r, debug.Stack())
		}
	}()
	for _, p := range patterns {
		if strings.HasSuffix(p, ".go") {
			return nil, fmt.Errorf("esgo: %s is a file; compile its package instead", p)
		}
	}
	l, roots, diags, err := load(&cfg, patterns)
	if err != nil {
		return nil, err
	}
	if len(diags) > 0 {
		return nil, sortDiags(diags)
	}
	p := &Program{
		loader: l, syms: map[string]*Sym{}, types: map[string]*TypeInfo{}, facts: map[string]*FuncFacts{},
		directives: map[string]map[string]bool{}, reassigned: map[*Sym]bool{},
	}
	for _, s := range p.order {
		p.collectDirectives(s)
	}
	for _, s := range p.order {
		if err := p.lowerPackage(s); err != nil {
			return nil, err
		}
	}
	if len(p.diags) > 0 {
		return nil, sortDiags(p.diags)
	}
	p.prune(roots)
	return p.generate(roots)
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
