package compiler

import (
	"cmp"
	"go/types"
	"maps"
	"slices"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
	"pkg.termer.net/esgo/compiler/internal/js"
)

// Kind is a kind of declaration.
type Kind string

const (
	ImportDecl Kind = "import"
	ConstDecl  Kind = "const"
	VarDecl    Kind = "var"
	FuncDecl   Kind = "func"
	TypeDecl   Kind = "type"
	// InitDecl is a statement that runs when the module loads.
	InitDecl Kind = "init"
	// ModuleDecl is an import of a JavaScript module with meta.Import. Its Name is
	// that of the variable.
	ModuleDecl Kind = "module"
	// ExportList exports names that differ from those in the module.
	ExportList Kind = "export"
)

// Decl describes a part of a module.
type Decl struct {
	Kind Kind
	// Name is what the declaration is called in Go, such as Counter, or
	// Handle.Update for a method. For imports, it is the package's path. It is
	// empty for code that has no name in Go, such as an import of polyfills.
	Name string
	// JS is the name in the module, or empty if there is none. Several names
	// from one declaration are separated by commas.
	JS string
	// Type is the Go type of a function, variable, or constant, or the underlying
	// type of a type. It is empty for code that has no type in Go.
	Type string
	// Exported is set if other modules can import JS from this one.
	Exported bool
	// Code is the JavaScript code, without export. It is empty for types that only
	// exist in Go. Functions and classes are also valid as an expression.
	Code string
	// Funcs lists the function literals in Code, in the order that they start.
	Funcs []Func

	// moduleMap is the source map of the module as it was generated, and line and
	// col are where Code starts in it.
	moduleMap string
	line, col int
}

// Func is a function literal in the code of a declaration.
type Func struct {
	// Start and End are offsets in Code.
	Start, End int
	// Returned is set if the declaration is a function that returns the literal
	// directly.
	Returned bool
}

// SourceMap returns a source map for Code alone, or an empty string if there are
// no source maps. It is only created now, since few declarations need one.
func (d *Decl) SourceMap() string {
	if d.moduleMap == "" || d.Code == "" {
		return ""
	}
	return cutSourceMap(d.moduleMap, d.line, d.col, strings.Count(d.Code, "\n")+1)
}

// Change is a difference between two versions of a module.
type Change struct {
	// Path and Package are those of the File.
	Path, Package string
	// Old is nil if the declaration was added, and New is nil if it was removed.
	Old, New *Decl
}

// Diff returns the differences between the declarations of two results of the same
// configuration, ordered by file. It ignores the order of declarations, and
// changes that only affect source maps.
func Diff(old, new *Result) []Change {
	var out []Change
	a, b := old.Files, new.Files // sorted by path
	for len(a) > 0 || len(b) > 0 {
		order := 0
		switch {
		case len(a) == 0:
			order = 1
		case len(b) == 0:
			order = -1
		default:
			order = cmp.Compare(a[0].Path, b[0].Path)
		}
		var from, to File
		if order <= 0 {
			from, a = a[0], a[1:]
		}
		if order >= 0 {
			to, b = b[0], b[1:]
		}
		out = append(out, diffFile(from, to)...)
	}
	return out
}

func diffFile(old, new File) []Change {
	if len(old.Decls) > 0 && len(new.Decls) > 0 && &old.Decls[0] == &new.Decls[0] {
		return nil // the compiler did not generate it again
	}
	where := cmp.Or(new.Path, old.Path)
	pkg := cmp.Or(new.Package, old.Package)
	// Code without a name is matched by its order.
	type id struct {
		kind  Kind
		name  string
		inGo  bool
		index int
	}
	ids := func(decls []Decl) []id {
		count := map[id]int{}
		out := make([]id, len(decls))
		for i, d := range decls {
			k := id{kind: d.Kind, name: cmp.Or(d.Name, d.JS), inGo: d.Name != ""}
			if d.Kind == ImportDecl {
				k.name = d.Name // the names are what it imports
			}
			out[i] = k
			out[i].index = count[k]
			count[k]++
		}
		return out
	}
	before := map[id]*Decl{}
	for i, k := range ids(old.Decls) {
		before[k] = &old.Decls[i]
	}
	var out []Change
	for i, k := range ids(new.Decls) {
		d, was := &new.Decls[i], before[k]
		delete(before, k)
		if was == nil || was.JS != d.JS || was.Code != d.Code || was.Type != d.Type || was.Exported != d.Exported {
			out = append(out, Change{where, pkg, was, d})
		}
	}
	for i, k := range ids(old.Decls) {
		if before[k] != nil {
			out = append(out, Change{where, pkg, &old.Decls[i], nil})
		}
	}
	return out
}

// describe describes a declaration, apart from its code.
func (g *gen) describe(kind Kind, d *ir.Decl) Decl {
	out := Decl{Kind: kind, Name: d.Name}
	syms := d.Names
	if d.Sym != nil {
		syms = []*ir.Sym{d.Sym}
	}
	var names, goNames, typs []string
	for _, s := range syms {
		if s == nil {
			continue
		}
		names = append(names, g.names[s])
		if kind != FuncDecl {
			goNames = append(goNames, s.Name)
			if obj := g.pkg.source.types.Scope().Lookup(s.Name); obj != nil {
				typs = append(typs, types.TypeString(obj.Type(), nil))
			}
		}
	}
	if names == nil {
		return Decl{Kind: InitDecl} // var _ = f()
	}
	out.JS = strings.Join(names, ",")
	if kind != FuncDecl {
		out.Name, out.Type = strings.Join(goNames, ","), strings.Join(typs, ",")
	} else if d.Type != nil {
		out.Type = types.TypeString(d.Type, nil)
	}
	return out
}

// describeType describes a class or helper function of a type.
func (g *gen) describeType(ti *ir.TypeInfo, s js.Stmt) Decl {
	switch s := s.(type) {
	case js.Class:
		return Decl{Kind: TypeDecl, Name: ti.Sym.Name, JS: s.Name}
	case js.Func:
		return Decl{Kind: FuncDecl, JS: s.Name}
	}
	panic("esgo: unknown code for a type")
}

// finishDecls adds code to the descriptions of a module's statements, and then
// the types that have none.
func (g *gen) finishDecls(decls []Decl, code, sourceMap string, spans []js.Span) []Decl {
	typs := g.declaredTypes()
	listed := map[string]bool{}
	var out []Decl
	for i, d := range decls {
		if d.Kind == "" {
			continue // an empty line
		}
		span := spans[i]
		d.Code = code[span.Start:span.End]
		if d.Kind != ExportList {
			d.Code, d.Exported = strings.CutPrefix(d.Code, "export ")
		}
		start := span.End - len(d.Code)
		for _, f := range span.Funcs {
			d.Funcs = append(d.Funcs, Func{f.Start - start, f.End - start, f.Returned})
		}
		if d.Kind == TypeDecl {
			d.Type = typs[d.Name]
			listed[d.Name] = true
		}
		if d.moduleMap = sourceMap; d.moduleMap != "" {
			d.line = span.Line
			if d.Exported {
				d.col = len("export ")
			}
		}
		out = append(out, d)
	}
	for _, name := range slices.Sorted(maps.Keys(typs)) {
		if listed[name] {
			continue
		}
		out = append(out, Decl{Kind: TypeDecl, Name: name, Type: typs[name]})
	}
	return out
}

// declaredTypes returns the underlying types of the package's types, including
// those declared in functions.
func (g *gen) declaredTypes() map[string]string {
	out := map[string]string{}
	for id, obj := range g.pkg.info.Defs {
		t, ok := obj.(*types.TypeName)
		if !ok || id.Name == "_" || typeParam(t.Type()) != nil {
			continue
		}
		name := t.Name()
		if n := g.pkg.locals[t]; n > 0 {
			name += "$" + itoa(n)
		}
		under := t.Type().Underlying()
		if t.IsAlias() {
			under = types.Unalias(t.Type())
		}
		out[name] = types.TypeString(under, nil)
	}
	return out
}
