package compiler

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
	"pkg.termer.net/esgo/compiler/internal/js"
)

// Packages imported with //js:dynamic are loaded with import(), by meta.Dyn and
// meta.MustDyn. Other code must not need them. Uses of their functions and
// variables are found in the Go source, since inlining could hide them. Whether a
// type needs code from its package is found in the IR.

// importSpec is an import in a file.
type importSpec struct {
	path    string
	pos     token.Pos
	dynamic bool
}

// findImports reads the imports of a package, and its //js:dynamic comments. It
// calls mark for each comment that has an effect.
func (s *source) findImports(mark func(*ast.Comment), errorf func(token.Pos, string, ...any)) {
	isDynamic := func(groups ...*ast.CommentGroup) bool {
		found := false
		for _, g := range groups {
			if g == nil {
				continue
			}
			for _, c := range g.List {
				if name, _, _ := strings.Cut(c.Text, " "); name == "//js:dynamic" {
					mark(c)
					found = true
				}
			}
		}
		return found
	}
	s.dynamic = map[string]bool{}
	for _, f := range s.files {
		if isDynamic(f.Doc) {
			s.dynamicOnly = true
		}
		for _, d := range f.Decls {
			d, ok := d.(*ast.GenDecl)
			if !ok || d.Tok != token.IMPORT {
				continue
			}
			for _, spec := range d.Specs {
				spec := spec.(*ast.ImportSpec)
				p, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					continue
				}
				i := importSpec{path: p, pos: spec.Pos()}
				i.dynamic = isDynamic(spec.Doc, spec.Comment) || len(d.Specs) == 1 && isDynamic(d.Doc)
				if i.dynamic && spec.Name != nil && spec.Name.Name == "_" {
					errorf(spec.Pos(), "a blank import cannot be dynamic, because nothing would load it")
				}
				s.dynamic[p] = s.dynamic[p] || i.dynamic
				s.importSpecs = append(s.importSpecs, i)
			}
		}
	}
	for _, i := range s.importSpecs {
		if s.dynamic[i.path] && !i.dynamic {
			errorf(i.pos, "%s must be imported with //js:dynamic here too, because another import in this package is", i.path)
		}
	}
	maps.DeleteFunc(s.dynamic, func(_ string, dynamic bool) bool { return !dynamic })
}

// isDyn reports whether fn is meta.Dyn or meta.MustDyn.
func isDyn(fn *types.Func) bool {
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == metaPath && (fn.Name() == "Dyn" || fn.Name() == "MustDyn")
}

// dyn lowers a call to meta.Dyn or meta.MustDyn.
func (l *lower) dyn(call *ast.CallExpr, fn *types.Func) ir.Expr {
	lit, ok := ast.Unparen(call.Args[0]).(*ast.FuncLit)
	if !ok {
		l.errorf(call.Args[0], "meta.%s needs a function literal, to know which packages to load", fn.Name())
		return &ir.Undefined{}
	}
	noAwait := l.noAwait
	l.noAwait = false
	f := l.funcLit(lit, false)
	l.noAwait = noAwait

	// Constants, and types that need no code, do not have to be loaded.
	found := map[string]bool{}
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			if obj := l.info.Uses[id]; l.needsPackage(obj) {
				found[obj.Pkg().Path()] = true
			}
		}
		return true
	})
	l.findNeeds(f, false, call.Pos(), func(pkg string, _ token.Pos, _ string) { found[pkg] = true })
	if len(found) == 0 {
		l.errorf(call, "this does not use any code of a package that is imported with //js:dynamic")
	}
	x := &ir.Dyn{Pkgs: slices.Sorted(maps.Keys(found)), F: f, Must: fn.Name() == "MustDyn"}
	l.calleeAsync = true
	if noAwait {
		return &ir.Call{Fun: &ir.Func{Async: true, OneLine: true, Body: []ir.Stmt{&ir.ExprStmt{X: x}}}}
	}
	l.markAsync(call, "meta."+fn.Name())
	return x
}

// needsPackage reports whether obj is a function or variable of a dynamic package.
func (l *lower) needsPackage(obj types.Object) bool {
	if obj == nil || obj.Pkg() == nil || !l.src.dynamic[obj.Pkg().Path()] {
		return false
	}
	if dep := l.sources[obj.Pkg().Path()]; dep == nil || dep.std {
		return false // checkDynamic reports the import
	}
	switch obj := obj.(type) {
	case *types.Func:
		recv := obj.Signature().Recv()
		return recv == nil || !isInterface(recv.Type())
	case *types.Var:
		return obj.Parent() == obj.Pkg().Scope() // not a field
	}
	return false
}

// canInline reports whether a function's body can go in this package. If it
// loads packages, or uses ones that are dynamic here, it must stay in its own.
func (l *lower) canInline(fn *types.Func, body *inlineBody) bool {
	if fn.Pkg() == l.src.types {
		return true
	}
	if l.src.dynamic[fn.Pkg().Path()] {
		return false // it could use packages that are not loaded either
	}
	ok := true
	for _, n := range []any{body.stmt, body.result} {
		ir.Walk(n, func(n any) bool {
			switch n := n.(type) {
			case *ir.Dyn:
				ok = false
			case *ir.SymRef:
				ok = ok && !l.src.dynamic[n.Sym.Pkg]
			case *ir.Copy:
				ok = ok && !l.holdsDynamic(n.Type)
			case *ir.Equal:
				ok = ok && !l.holdsDynamic(n.Of)
			default:
				if ti := nodeType(n); ti != nil && ti.Named != nil {
					ok = ok && !l.holdsDynamic(ti.Named)
				}
			}
			return ok
		})
	}
	return ok
}

// nodeType returns the type that a node needs something of, if any.
func nodeType(n any) *ir.TypeInfo {
	switch n := n.(type) {
	case *ir.Construct:
		return n.Type
	case *ir.ToIface:
		return n.Type
	case *ir.TypeTest:
		return n.Type
	case *ir.JSON:
		return n.Type
	case *ir.Equal:
		return n.Type
	}
	return nil
}

func (l *lower) isDynamicType(ti *ir.TypeInfo) bool {
	return ti != nil && ti.Sym != nil && l.src.dynamic[ti.Sym.Pkg]
}

// holdsDynamic reports whether t is a type of a dynamic package, or a struct or
// array that directly contains one.
func (l *lower) holdsDynamic(t types.Type) bool {
	if len(l.src.dynamic) == 0 {
		return false
	}
	if a, ok := t.Underlying().(*types.Array); ok && typeParam(t) == nil {
		return l.holdsDynamic(a.Elem())
	}
	if n := namedType(t); n != nil && n.Obj().Pkg() != nil && l.src.dynamic[n.Obj().Pkg().Path()] {
		return true
	}
	if l.structType(t) != nil {
		for f := range l.structType(t).Fields() {
			if l.holdsDynamic(f.Type()) {
				return true
			}
		}
	}
	return false
}

// checkDynamic reports code that needs a dynamic package outside of meta.Dyn.
func (l *lower) checkDynamic() {
	for _, i := range l.src.importSpecs {
		dep := l.sources[i.path]
		switch {
		case i.dynamic && (dep == nil || dep.std):
			l.errorAt(i.pos, "%s cannot be imported dynamically, because it is not compiled from a package of the program", i.path)
			return
		case !i.dynamic && dep != nil && dep.dynamicOnly:
			l.errorAt(i.pos, "package %s must be imported with //js:dynamic", dep.name)
		}
	}
	if len(l.src.dynamic) == 0 {
		return
	}

	var loaded []ast.Node // the functions passed to meta.Dyn
	for _, f := range l.src.files {
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && len(call.Args) == 1 && isDyn(calledFunc(l.info, call)) {
				loaded = append(loaded, call.Args[0])
			}
			return true
		})
	}
	bad := false
	for id, obj := range l.info.Uses {
		if !l.needsPackage(obj) || slices.ContainsFunc(loaded, func(n ast.Node) bool { return n.Pos() <= id.Pos() && id.Pos() < n.End() }) {
			continue
		}
		name := obj.Pkg().Name() + "." + obj.Name()
		if fn, ok := obj.(*types.Func); ok {
			name = displayName(l.src, fn)
		}
		bad = true
		l.errorAt(id.Pos(), "%s can only be used in meta.Dyn or meta.MustDyn, because its package is imported dynamically", name)
	}
	if bad {
		return // the same problems would be found again
	}

	report := func(_ string, pos token.Pos, what string) {
		l.errorAt(pos, "%s outside of meta.Dyn or meta.MustDyn, because its package is imported dynamically", what)
	}
	for _, d := range l.pkg.decls {
		if d.Func != nil {
			l.findNeeds(d.Func, false, d.Pos, report)
		}
		l.findNeeds(d.Init, false, d.Pos, report)
	}
	for _, init := range l.pkg.inits {
		l.findNeeds(init, false, token.NoPos, report)
	}
	for _, ti := range l.pkg.types {
		for _, f := range ti.Forwarders {
			l.findNeeds(f.Func, false, ti.Pos, report)
		}
		for _, c := range ti.Codecs() {
			if c.Decl != nil {
				f := c.Decl.Func
				if c.Fresh != nil {
					f = c.Fresh
				}
				l.findNeeds(f, false, ti.Pos, report)
			}
		}
	}
}

// findNeeds reports nodes that need code of a dynamic package which is not
// loaded. This must not depend on what the rest of the program does, or whether it
// is a development build. So it expects every type that could need a class to have
// one.
func (l *lower) findNeeds(n any, loaded bool, pos token.Pos, report func(pkg string, pos token.Pos, what string)) {
	need := func(s *ir.Sym, format string) {
		report(s.Pkg, pos, fmt.Sprintf(format, path.Base(s.Pkg)+"."+s.Name))
	}
	ir.Walk(n, func(n any) bool {
		if o, ok := l.pkg.origins[n]; ok {
			pos = o.pos
		}
		switch n := n.(type) {
		case *ir.Dyn:
			l.findNeeds(n.F, true, pos, report)
			return false
		case *ir.Copy:
			l.checkCopy(n.Type, loaded, need)
			return true
		case *ir.Equal:
			l.checkEqual(n.Of, loaded, need)
			return true
		case *ir.SymRef:
			if !loaded && l.src.dynamic[n.Sym.Pkg] {
				s := *n.Sym
				s.Name = strings.Replace(s.Name, "_", ".", 1) // a method
				need(&s, "this needs %s, which cannot be used")
			}
			return true
		}
		ti := nodeType(n)
		if loaded || !l.isDynamicType(ti) {
			return true
		}
		switch n := n.(type) {
		case *ir.JSON:
			if n.Encode {
				need(ti.Sym, "%s cannot be encoded as JSON")
			} else {
				need(ti.Sym, "%s cannot be decoded from JSON")
			}
		case *ir.TypeTest:
			need(ti.Sym, "%s cannot be checked for")
		case *ir.Construct:
			if hasClass(ti) {
				need(ti.Sym, "%s has methods or //js:typed, so it cannot be created")
			}
		case *ir.ToIface:
			if ti.Struct == nil && hasClass(ti) {
				need(ti.Sym, "%s has methods, so it cannot be stored in an interface")
			}
		}
		return true
	})
}

// hasClass reports whether a type could have a class.
func hasClass(ti *ir.TypeInfo) bool { return ti.Typed || len(ti.Forwarders) > 0 }

func (l *lower) checkCopy(t types.Type, loaded bool, need func(s *ir.Sym, format string)) {
	if a, ok := t.Underlying().(*types.Array); ok && typeParam(t) == nil {
		l.checkCopy(a.Elem(), loaded, need)
		return
	}
	if !l.copied(t) {
		return
	}
	ti := l.typeInfo(t)
	nested := false
	for f := range l.structType(t).Fields() {
		nested = nested || l.copied(f.Type())
	}
	if l.isDynamicType(ti) {
		// Its package contains what it needs, if that is loaded.
		if !loaded && (hasClass(ti) || nested) {
			need(ti.Sym, "%s cannot be copied")
		}
		return
	}
	for f := range l.structType(t).Fields() {
		// The code for this could be a function of this package.
		l.checkCopy(f.Type(), false, need)
	}
}

func (l *lower) checkEqual(t types.Type, loaded bool, need func(s *ir.Sym, format string)) {
	ti := l.typeInfo(t)
	if l.isDynamicType(ti) {
		if !loaded {
			need(ti.Sym, "%s cannot be compared")
		}
		return
	}
	for f := range l.structType(t).Fields() {
		if l.structType(f.Type()) != nil {
			l.checkEqual(f.Type(), false, need)
		}
	}
}

// load returns a promise for the modules that a Dyn needs, and a pattern for
// their names, or nil if it does not refer to them.
func (g *gen) load(d *ir.Dyn) (promise, names js.Expr) {
	used := map[string]bool{}
	g.eachRef([]any{d.F}, func(pkg, _ string) { used[pkg] = true })
	var calls, idents []js.Expr
	any := false
	for _, imp := range d.Pkgs {
		any = any || used[imp]
		calls = append(calls, js.Call{Fun: js.Ident{Name: "import"}, Args: js.Args(js.Str{Value: g.loadFrom(imp)})})
		idents = append(idents, js.Ident{Name: g.imports[imp]})
	}
	promise, names = calls[0], idents[0]
	if len(calls) > 1 {
		promise = js.Call{Fun: js.Member{X: js.Ident{Name: "Promise"}, Name: "all"}, Args: js.Args(js.Array{List: js.Args(calls...)})}
		names = js.Array{List: js.Args(idents...)}
	}
	if !any {
		names = nil
	}
	return promise, names
}

func (g *gen) dyn(d *ir.Dyn) js.Expr {
	promise, names := g.load(d)
	f := g.expr(d.F).(js.Arrow)
	if names != nil {
		f.Params = []js.Param{{Pattern: names}}
	}
	if !d.Must {
		return js.Unary{Op: "await", X: js.Call{Fun: g.polyfill("dyn"), Args: js.Args(promise, f)}}
	}
	var x js.Expr = js.Call{Fun: f, Args: js.Args(js.Unary{Op: "await", X: promise})}
	if f.Async {
		x = js.Unary{Op: "await", X: x}
	}
	return x
}

// dynBlock returns a block for a MustDyn, unless its function returns early.
func (g *gen) dynBlock(d *ir.Dyn) (js.Stmt, bool) {
	body := d.F.(*ir.Func).Body
	simple := d.Must
	ir.Walk(body, func(n any) bool {
		switch n.(type) {
		case *ir.Func:
			return false
		case *ir.Return, *ir.DeferScope:
			simple = false
		}
		return simple
	})
	if !simple {
		return nil, false
	}
	promise, names := g.load(d)
	wait := js.Unary{Op: "await", X: promise}
	var first js.Stmt = js.ExprStmt{X: wait}
	if names != nil {
		first = js.VarDecl{Kind: "const", Decls: []js.Declarator{{Target: names, Init: wait}}}
	}
	return js.Block{Body: append([]js.Stmt{first}, g.stmts(body)...)}, true
}

// dynamicPackages returns the packages that code loads, sorted.
func dynamicPackages(everything []any) []string {
	found := map[string]bool{}
	for _, n := range everything {
		ir.Walk(n, func(n any) bool {
			if d, ok := n.(*ir.Dyn); ok {
				for _, p := range d.Pkgs {
					found[p] = true
				}
			}
			return true
		})
	}
	return slices.Sorted(maps.Keys(found))
}

// warnStatic finds dynamic imports of packages that are always loaded already.
func (p *program) warnStatic(res *Result) {
	if !slices.ContainsFunc(res.Files, func(f File) bool {
		return slices.ContainsFunc(f.Imports, func(i Import) bool { return i.Dynamic })
	}) {
		return
	}
	files := map[string]*File{}
	for i := range res.Files {
		files[res.Files[i].Path] = &res.Files[i]
	}
	// reach returns the modules that loading one loads, and what imports each.
	reach := func(from string, dynamic bool) map[string]string {
		out := map[string]string{from: ""}
		queue := []string{from}
		for len(queue) > 0 {
			f := files[queue[0]]
			queue = queue[1:]
			for _, i := range f.Imports {
				if _, ok := out[i.Path]; !ok && files[i.Path] != nil && (dynamic || !i.Dynamic) {
					out[i.Path] = f.Path
					queue = append(queue, i.Path)
				}
			}
		}
		return out
	}
	var entries []map[string]string
	var all []map[string]string
	for _, e := range res.Entries {
		if files[e] != nil {
			entries = append(entries, reach(e, false))
			all = append(all, reach(e, true))
		}
	}
	name := func(path string) string { return p.sources[files[path].Package].name }
	for i := range res.Files {
		f := &res.Files[i]
		for _, imp := range f.Imports {
			if !imp.Dynamic || files[imp.Path] == nil {
				continue
			}
			// It is loaded if this module needs it, or every page that can get here.
			from := reach(f.Path, false)
			if _, ok := from[imp.Path]; !ok {
				from = nil
				for j, e := range entries {
					if _, ok := all[j][f.Path]; !ok {
						continue
					}
					if _, ok := e[imp.Path]; !ok {
						from = nil
						break
					}
					from = e
				}
			}
			if from == nil {
				continue
			}
			chain := name(imp.Path)
			for at := from[imp.Path]; at != ""; at = from[at] {
				chain = name(at) + " → " + chain
			}
			src := p.sources[f.Package]
			at := slices.IndexFunc(src.importSpecs, func(i importSpec) bool { return i.path == imp.Package })
			d := Diagnostic{Message: fmt.Sprintf("importing %s dynamically has no effect, because it is already loaded by other imports: %s", imp.Package, chain)}
			if at >= 0 {
				d.Pos = p.fset.Position(src.importSpecs[at].pos)
			}
			res.Warnings = append(res.Warnings, d)
		}
	}
	res.Warnings = sortDiags(res.Warnings)
}
