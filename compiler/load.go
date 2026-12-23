package compiler

import (
	"embed"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path"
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
	path     string
	name     string
	dir      string
	files    []*ast.File
	types    *types.Package
	info     *types.Info
	imports  []string // paths of imported packages to compile, sorted
	external string   // URL to import instead of compiling the package
	std      bool
}

// loader finds and type-checks packages.
type loader struct {
	cfg     *Config
	fset    *token.FileSet
	sources map[string]*source
	order   []*source // dependencies first
	js      *types.Package
	meta    *types.Package
	real    map[string]*types.Package // packages that user code was checked against
}

func load(cfg *Config, patterns []string) (*loader, []*source, []Diagnostic, error) {
	l := &loader{cfg: cfg, fset: token.NewFileSet(), sources: map[string]*source{}, real: map[string]*types.Package{}}
	env := append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	env = append(env, cfg.Env...)
	tags := append([]string{"esgo"}, cfg.Tags...)
	base := packages.Config{Dir: cfg.Dir, Env: env, Fset: l.fset, BuildFlags: []string{"-tags=" + strings.Join(tags, ",")}}

	// List everything first, to find which dependencies need source.
	list := base
	list.Mode = packages.NeedName | packages.NeedImports | packages.NeedDeps | packages.NeedModule | packages.NeedFiles
	found, err := packages.Load(&list, patterns...)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(found) == 0 {
		return nil, nil, nil, errors.New("no packages matched")
	}
	var paths, roots []string
	packages.Visit(found, nil, func(p *packages.Package) {
		if p.Module != nil || slices.Contains(found, p) {
			paths = append(paths, p.PkgPath)
		}
	})
	for _, p := range found {
		roots = append(roots, p.PkgPath)
	}

	full := base
	full.Mode = packages.NeedName | packages.NeedImports | packages.NeedTypes | packages.NeedSyntax |
		packages.NeedTypesInfo | packages.NeedFiles | packages.NeedModule
	pkgs, err := packages.Load(&full, append(paths, "syscall/js")...)
	if err != nil {
		return nil, nil, nil, err
	}
	var diags []Diagnostic
	byPath := map[string]*packages.Package{}
	for _, p := range pkgs {
		byPath[p.PkgPath] = p
		for _, e := range p.Errors {
			diags = append(diags, goError(e))
		}
	}
	if len(diags) > 0 {
		return nil, nil, diags, nil
	}
	l.js = byPath["syscall/js"].Types
	for _, p := range paths {
		pkg := byPath[p]
		if pkg == nil {
			return nil, nil, nil, fmt.Errorf("package %s was listed but not loaded", p)
		}
		for path, dep := range pkg.Imports {
			if dep.Types != nil {
				l.real[path] = dep.Types
			}
		}
		if p == metaPath {
			continue
		}
		s := &source{path: p, name: pkg.Name, files: pkg.Syntax, types: pkg.Types, info: pkg.TypesInfo, external: cfg.External[p]}
		if len(pkg.GoFiles) > 0 {
			s.dir = path.Dir(pkg.GoFiles[0])
		}
		l.sources[p] = s
	}
	for _, p := range paths {
		if s := l.sources[p]; s != nil {
			for path := range byPath[p].Imports {
				s.imports = append(s.imports, path)
			}
			slices.Sort(s.imports)
		}
	}

	var visit func(p string) error
	done := map[string]bool{}
	visit = func(p string) error {
		if done[p] || p == metaPath || p == "syscall/js" || p == "unsafe" {
			return nil
		}
		done[p] = true
		s := l.sources[p]
		if s == nil {
			if s, err = l.loadStd(p); err != nil {
				return err
			}
			if s == nil {
				return nil // unsupported, which is reported where it is used
			}
		}
		for _, dep := range s.imports {
			if err := visit(dep); err != nil {
				return err
			}
		}
		l.order = append(l.order, s)
		return nil
	}
	var rootSources []*source
	for _, p := range roots {
		if err := visit(p); err != nil {
			return nil, nil, nil, err
		}
		rootSources = append(rootSources, l.sources[p])
	}
	return l, rootSources, nil, nil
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
	s := &source{path: p, dir: dir, std: true}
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
	}
	if len(s.files) == 0 {
		return nil, nil
	}
	s.name = s.files[0].Name.Name
	s.info = &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
		Uses: map[*ast.Ident]types.Object{}, Implicits: map[ast.Node]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{}, Scopes: map[ast.Node]*types.Scope{},
		Instances: map[*ast.Ident]types.Instance{},
	}
	conf := types.Config{Importer: l}
	if s.types, err = conf.Check(p, l.fset, s.files, s.info); err != nil {
		return nil, fmt.Errorf("esgo's version of %s: %w", p, err)
	}
	for _, imp := range s.types.Imports() {
		s.imports = append(s.imports, imp.Path())
	}
	slices.Sort(s.imports)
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
