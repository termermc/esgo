package compiler

import (
	"cmp"
	"embed"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// stdFiles holds esgo's implementations of standard library packages. Each is
// type-checked on its own, and stands in for the real package at compile time.
//
//go:embed _std
var stdFiles embed.FS

const metaPath = "pkg.termer.net/esgo/meta"

// metaStub declares the parts of meta that esgo's standard library uses. User
// code imports the real package.
const metaStub = `package meta

import "syscall/js"

func As[T any](v js.Value) T { panic("") }
`

// source is a type-checked package to compile.
type source struct {
	embeds   map[string][]byte // files in go:embed comments, by path
	path     string
	name     string
	files    []*ast.File
	types    *types.Package
	info     *types.Info
	imports  []string // paths of imported packages, sorted
	external string   // URL to import instead of compiling the package
	std      bool
	// directives holds the //js: comments of functions and types by key, and
	// methods those of interface methods.
	directives map[string]map[string]bool
	methods    map[*types.Func]map[string]bool
	// locals numbers types that are declared in functions, since they can have
	// the same name.
	locals map[*types.TypeName]int
	// texts holds the text of each file, in the order of files.
	texts [][]byte
	diags []Diagnostic // problems with directives
	// forbidden holds the //js:forbid comments of declarations by key, and marks
	// those of statements.
	forbidden map[string]*forbidden
	marks     map[ast.Stmt]*forbidden
	srcDecls  []*sourceDecl // set by sourceDecls
	// removed holds the parts of the source that fold removed.
	removed []span

	importSpecs []importSpec
	dynamic     map[string]bool // packages imported with //js:dynamic
	dynamicOnly bool            // others must import this one with //js:dynamic
}

// loader holds the packages that are being compiled.
type loader struct {
	cfg     *Config
	fset    *token.FileSet
	sources map[string]*source
	js      *types.Package
	meta    *types.Package
}

func newInfo() *types.Info {
	return &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{}, Implicits: map[ast.Node]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{}, Scopes: map[ast.Node]*types.Scope{},
		Instances: map[*ast.Ident]types.Instance{}, FileVersions: map[*ast.File]string{},
	}
}

// numberLocals finds the types that are declared in functions.
func (s *source) numberLocals() {
	var found []*types.TypeName
	for _, obj := range s.info.Defs {
		if t, ok := obj.(*types.TypeName); ok && t.Parent() != nil && t.Parent() != s.types.Scope() && typeParam(t.Type()) == nil {
			found = append(found, t)
		}
	}
	slices.SortFunc(found, func(a, b *types.TypeName) int { return cmp.Compare(a.Pos(), b.Pos()) })
	s.locals = map[*types.TypeName]int{}
	count := map[string]int{}
	for _, t := range found {
		count[t.Name()]++
		s.locals[t] = count[t.Name()]
	}
}

// Import implements types.Importer for esgo's standard library.
func (l *loader) Import(p string) (*types.Package, error) {
	switch p {
	case "syscall/js":
		return l.js, nil
	case metaPath:
		if l.meta == nil {
			f, err := parser.ParseFile(l.fset, "meta.go", metaStub, 0)
			if err != nil {
				return nil, err
			}
			conf := types.Config{Importer: l}
			if l.meta, err = conf.Check(metaPath, l.fset, []*ast.File{f}, nil); err != nil {
				return nil, err
			}
		}
		return l.meta, nil
	}
	s, err := l.loadStd(p)
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, fmt.Errorf("esgo's standard library has no package %s", p)
	}
	return s.types, nil
}

// loadStd loads esgo's version of a standard library package. It returns nil if
// there is none.
func (l *loader) loadStd(p string) (*source, error) {
	if s := l.sources[p]; s != nil {
		return s, nil
	}
	dir := "_std/" + p
	entries, err := stdFiles.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	s := &source{path: p, std: true}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		data, err := stdFiles.ReadFile(dir + "/" + e.Name())
		if err != nil {
			return nil, err
		}
		f, err := parser.ParseFile(l.fset, "esgo/"+dir+"/"+e.Name(), data, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		s.files = append(s.files, f)
		s.texts = append(s.texts, data)
	}
	if len(s.files) == 0 {
		return nil, nil
	}
	s.name = s.files[0].Name.Name
	s.info = newInfo()
	conf := types.Config{Importer: l}
	if s.types, err = conf.Check(p, l.fset, s.files, s.info); err != nil {
		return nil, fmt.Errorf("esgo's version of %s: %w", p, err)
	}
	for _, imp := range s.types.Imports() {
		s.imports = append(s.imports, imp.Path())
	}
	slices.Sort(s.imports)
	s.numberLocals()
	l.collectDirectives(s)
	for _, f := range s.files {
		s.fold(f)
	}
	l.sources[p] = s
	return s, nil
}

func goError(e packages.Error) Diagnostic {
	d := Diagnostic{Message: e.Msg}
	parts := strings.Split(e.Pos, ":")
	if n := len(parts); n >= 3 {
		fmt.Sscan(parts[n-2], &d.Pos.Line)
		fmt.Sscan(parts[n-1], &d.Pos.Column)
		d.Pos.Filename = strings.Join(parts[:n-2], ":")
	} else if n == 2 {
		fmt.Sscan(parts[1], &d.Pos.Line)
		d.Pos.Filename = parts[0]
	}
	return d
}
