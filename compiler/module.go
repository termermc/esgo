package compiler

import (
	"cmp"
	"fmt"
	"go/types"
	"io/fs"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
	"pkg.termer.net/esgo/compiler/internal/js"
)

// polyfillPath returns where the polyfills go.
func (l *loader) polyfillPath() string { return cmp.Or(l.cfg.Polyfills, DefaultPolyfills) }

// rewrite applies f to every expression in a tree, children first, and returns
// the result. It modifies the tree.
func rewrite(n any, f func(ir.Expr) ir.Expr) any {
	var visit func(v reflect.Value)
	visit = func(v reflect.Value) {
		if v.Kind() == reflect.Pointer {
			v = v.Elem()
		}
		if v.Kind() != reflect.Struct {
			return
		}
		for i := range v.NumField() {
			field := v.Field(i)
			switch field.Kind() {
			case reflect.Interface:
				if !field.IsNil() && ir.IsNode(field.Interface()) {
					field.Set(reflect.ValueOf(rewrite(field.Interface(), f)))
				}
			case reflect.Slice:
				for j := range field.Len() {
					e := field.Index(j)
					if e.Kind() == reflect.Interface && !e.IsNil() {
						e.Set(reflect.ValueOf(rewrite(e.Interface(), f)))
					} else if e.Kind() == reflect.Struct || e.Type() == reflect.TypeFor[*ir.Case]() {
						visit(e)
					}
				}
			}
		}
	}
	visit(reflect.ValueOf(n))
	return f(n)
}

// modulePaths decides where each package's module goes. Packages inside the
// entry package's directory are placed relative to it, and others go in a
// directory named after their import path.
func modulePaths(pkgs []*loweredPkg, roots []*source, polyfills string) (map[string]string, error) {
	base := roots[0].path
	if len(roots) > 1 {
		base = path.Dir(base)
		for _, r := range roots[1:] {
			for base != "." && base != r.path && !strings.HasPrefix(r.path, base+"/") {
				base = path.Dir(base)
			}
		}
	}
	out := map[string]string{}
	used := map[string]string{polyfills: "esgo's polyfills"}
	for _, p := range pkgs {
		file := p.path + ".js"
		if p.path == base && !p.std {
			file = path.Base(p.path) + ".js"
			if p.name == "main" {
				file = "main.js"
			}
		} else if rel, ok := strings.CutPrefix(p.path, base+"/"); ok && !p.std {
			file = rel + ".js"
		}
		if other := used[file]; other != "" {
			return nil, fmt.Errorf("packages %s and %s would both be compiled to %s", other, p.path, file)
		}
		used[file] = p.path
		out[p.path] = file
	}
	return out, nil
}

// relative returns the import specifier for a module from another one.
func relative(from, to string) string {
	dir := path.Dir(from)
	up := ""
	for dir != "." && !strings.HasPrefix(to, dir+"/") {
		dir = path.Dir(dir)
		up += "../"
	}
	if dir != "." {
		to = strings.TrimPrefix(to, dir+"/")
	}
	if up == "" {
		up = "./"
	}
	return up + to
}

// generate returns the output, and how many modules had to be generated again.
func (p *program) generate(roots []*source) (*Result, int, error) {
	var pkgs []*loweredPkg
	for _, pkg := range p.lowered {
		if pkg.external == "" {
			pkgs = append(pkgs, pkg)
		}
	}
	if f := p.polyfillPath(); !fs.ValidPath(f) || path.Ext(f) != ".js" {
		return nil, 0, fmt.Errorf("Config.Polyfills must be a relative path that ends with .js, not %q", f)
	}
	paths, err := modulePaths(pkgs, roots, p.polyfillPath())
	if err != nil {
		return nil, 0, err
	}
	out := &Result{}
	generated := 0
	add := func(f File) { out.Files = append(out.Files, f) }
	used := map[string]bool{}
	// Generate importers first, so that each package knows which unexported
	// names other modules use.
	crossRefs := map[string]map[string]bool{}
	states := map[*ir.TypeInfo]string{}
	loaded := map[string]bool{} // by import(), which must find a file
	p.findEffects()
	if p.cfg.Bundle {
		return p.bundle(pkgs, roots, paths, states)
	}
	for _, pkg := range slices.Backward(pkgs) {
		g := &gen{program: p, pkg: pkg, path: paths[pkg.path], names: map[*ir.Sym]string{}, imports: map[string]string{}, polyfills: map[string]bool{}, states: states}
		o, err := g.output(paths, crossRefs)
		if err != nil {
			return nil, 0, err
		}
		if g.uses != nil {
			generated++
		}
		for pkg, names := range o.uses {
			if crossRefs[pkg] == nil {
				crossRefs[pkg] = map[string]bool{}
			}
			maps.Copy(crossRefs[pkg], names)
		}
		for _, i := range o.file.Imports {
			loaded[i.Package] = loaded[i.Package] || i.Dynamic
		}
		if o.file.Code == "" && !slices.Contains(roots, pkg.source) && !loaded[pkg.path] {
			continue
		}
		maps.Copy(used, o.polyfills)
		add(o.file)
	}
	if p.cfg.Development {
		// Like other unused code, this lets a module change without changing others.
		for _, p := range polyfills {
			used[p.name] = true
		}
	}
	if len(used) > 0 {
		f, err := p.polyfillModule(used)
		if err != nil {
			return nil, 0, err
		}
		add(f)
	}
	slices.SortFunc(out.Files, func(a, b File) int { return cmp.Compare(a.Path, b.Path) })
	for _, r := range roots {
		out.Entries = append(out.Entries, paths[r.path])
	}
	p.warnStatic(out)
	return out, generated, nil
}

// item is a top-level declaration, ready to print.
type item struct {
	stmt  js.Stmt
	blank bool // put an empty line before it
	decl  Decl // without its code
}

// moduleParts is everything that goes in a package's module.
type moduleParts struct {
	funcs, consts, vars, modules []*ir.Decl
	types                        []*ir.TypeInfo
	everything                   []any // all of its code
}

// collect finds what the program needs of the package.
func (g *gen) collect() *moduleParts {
	pr := g.pruner
	var funcs, consts, vars, modules []*ir.Decl
	for _, d := range g.pkg.decls {
		if !pr.live[d] {
			continue
		}
		if d.Module != "" {
			modules = append(modules, d)
		} else if d.Func != nil {
			if !d.Tidy {
				d.Func, d.Tidy = tidy(d.Func), true
			}
			funcs = append(funcs, d)
		} else if d.Sym != nil && d.Sym.Kind == ir.SymConst {
			consts = append(consts, d)
		} else {
			vars = append(vars, d)
		}
	}
	// Go zeroes every variable before running any initializer.
	slices.SortStableFunc(vars, func(a, b *ir.Decl) int {
		switch {
		case a.Zero == b.Zero:
			return 0
		case a.Zero:
			return -1
		}
		return 1
	})
	for _, d := range vars {
		if d.Init != nil && !d.Tidy {
			d.Tidy = true
			holder := tidy(&ir.Func{Body: []ir.Stmt{&ir.Return{X: d.Init}}})
			d.Init = holder.Body[0].(*ir.Return).X
		}
	}
	var liveTypes []*ir.TypeInfo
	for _, ti := range g.pkg.types {
		if ti.Emit || ti.NeedCopy || ti.NeedEq || slices.ContainsFunc(ti.Codecs(), func(c *ir.Codec) bool { return pr.live[c] }) {
			liveTypes = append(liveTypes, ti)
		}
	}

	return &moduleParts{funcs, consts, vars, modules, liveTypes, g.bodies(funcs, consts, vars, liveTypes)}
}

// eachName calls f for each name that the package declares, except for those of
// helpers.
func (g *gen) eachName(m *moduleParts, f func(s *ir.Sym)) {
	for _, d := range slices.Concat(m.funcs, m.consts, m.vars, m.modules) {
		if d.Sym != nil {
			f(d.Sym)
		}
		for _, s := range d.Names {
			if s != nil {
				f(s)
			}
		}
	}
	for _, ti := range m.types {
		if ti.Emit && ti.Sym != nil {
			f(ti.Sym)
		}
		for _, c := range ti.Codecs() {
			if g.pruner.live[c] {
				f(c.Decl.Sym)
			}
		}
	}
}

// chooseNames gives each name of the module its final name, and does the same for
// the modules that it imports.
func (g *gen) chooseNames(m *moduleParts, static, dynamic []string) {
	// Names used by JavaScript globals are avoided.
	taken := map[string]bool{}
	// Functions that copy or compare structs have parameters with these names, and refer to
	// imports and classes.
	params := map[string]bool{}
	globals := func(n any) {
		ir.Walk(n, func(n any) bool {
			switch n.(type) {
			case *ir.Copy, *ir.Equal:
				params["a"], params["b"], params["x"] = true, true, true
			}
			switch n := n.(type) {
			case *ir.Global:
				taken[n.Name] = true
			default:
				for _, name := range g.implied(n) {
					taken[name] = true
				}
			}
			return true
		})
	}
	for _, n := range m.everything {
		globals(n)
	}
	g.eachName(m, func(s *ir.Sym) {
		name := js.SafeName(s.Name)
		for taken[name] || s.Kind == ir.SymClass && params[name] {
			name += "$"
		}
		taken[name] = true
		g.names[s] = name
	})
	pkgNames := map[string]string{}
	for _, s := range g.sources {
		pkgNames[s.path] = s.name
	}
	for _, imp := range slices.Concat(static, dynamic) {
		base := js.SafeName(pkgNames[imp])
		name := base
		for i := 1; taken[name] || params[name]; i++ {
			name = fmt.Sprintf("%s$%d", base, i)
		}
		taken[name] = true
		g.imports[imp] = name
	}
}

// nameLocals gives the module's local variables their final names.
func (g *gen) nameLocals(everything []any) {
	nm := &namer{outer: func(n any) []string {
		var roots []string
		switch n := n.(type) {
		case *ir.SymRef:
			if g.inlined(n.Sym) != nil {
				return nil
			}
			return []string{g.outerName(n.Sym)}
		case *ir.Global:
			return []string{n.Name}
		case *ir.Construct:
			if n.Type.Emit {
				return []string{g.outerName(n.Type.Sym)}
			}
		case *ir.TypeTest:
			if n.Type != nil {
				return []string{g.outerName(n.Type.Sym)}
			}
		case *ir.ToIface:
			if n.Type.Sym != nil {
				return []string{g.outerName(n.Type.Sym)}
			}
		case *ir.JSON:
			return []string{g.outerName(n.Codec().Decl.Sym)}
		case *ir.Equal:
			roots = g.equalRoots(n.Of)
			if !g.argsMatter(n.Of, true) {
				return roots
			}
		case *ir.Copy:
			return g.copyRoots(n.Type)
		}
		names := g.implied(n)
		if g.chunk != nil {
			for i, name := range names {
				if short := g.chunk.names["."+name]; short != "" {
					names[i] = short
				}
			}
		}
		return append(roots, names...)
	}}
	if g.chunk != nil {
		nm.short = true
	}
	for _, n := range everything {
		if f, ok := n.(*ir.Func); ok {
			nm.scope(f.Params, f.Body)
		} else if body, ok := n.([]ir.Stmt); ok {
			nm.scope(nil, body)
		} else {
			nm.nested(n)
		}
	}
}

// body generates the module's declarations and other statements.
func (g *gen) body(m *moduleParts) []item {
	funcs, consts, vars, modules, liveTypes := m.funcs, m.consts, m.vars, m.modules, m.types
	exportable := func(s *ir.Sym) bool {
		return s != nil && g.chunk == nil && g.pkg.name != "main" && (s.Exported || g.exportsHelper(s.Name))
	}
	exportName := func(s *ir.Sym) bool {
		if !exportable(s) {
			return false
		}
		if g.names[s] != s.Name {
			g.exports = append(g.exports, g.names[s]+" as "+s.Name)
			return false
		}
		return true
	}

	var body []item
	add := func(s js.Stmt, blank bool, d Decl) { body = append(body, item{s, blank, d}) }
	addType := func(ti *ir.TypeInfo) {
		for _, s := range g.typeDecls(ti, exportName) {
			add(s, true, g.describeType(ti, s))
		}
	}
	for i, d := range consts {
		if g.chunk != nil && g.chunk.names[symKey(d.Sym)] == "" {
			continue // its value is used directly
		}
		s := js.Stmt(js.VarDecl{Kind: "const", Decls: []js.Declarator{{Target: js.Ident{Name: g.names[d.Sym]}, Init: g.expr(d.Init)}}})
		s = js.StmtWithLoc(s, int(d.NamePos))
		if exportName(d.Sym) {
			s = js.ExportDecl{Decl: s}
		}
		add(s, i == 0 || d.BlankBefore, g.describe(ConstDecl, d))
	}

	// Classes are not hoisted, so those that variables need go first.
	early := g.classesFor(vars)
	for _, ti := range liveTypes {
		if early[ti] {
			addType(ti)
		}
	}
	for i, d := range vars {
		add(js.StmtWithLoc(g.variable(d, exportName), int(d.NamePos)), i == 0, g.describe(VarDecl, d))
	}

	// Each class goes after its type's last method.
	after := map[*ir.Decl][]*ir.TypeInfo{}
	var loose []*ir.TypeInfo
	for _, ti := range liveTypes {
		if early[ti] {
			continue
		}
		var last *ir.Decl
		if ti.Sym != nil {
			for _, d := range funcs {
				if strings.HasPrefix(d.Sym.Name, ti.Sym.Name+"_") {
					last = d
				}
			}
		}
		if last != nil && ti.Emit {
			after[last] = append(after[last], ti)
		} else {
			loose = append(loose, ti)
		}
	}
	emitLoose := func(before int) {
		for len(loose) > 0 && (before < 0 || int(loose[0].Pos) < before) {
			addType(loose[0])
			loose = loose[1:]
		}
	}
	blank := true
	liveFuncs := map[*ir.Decl]bool{}
	for _, d := range funcs {
		liveFuncs[d] = true
	}
	for _, d := range g.pkg.decls {
		blank = blank || d.BlankBefore
		if !liveFuncs[d] {
			continue
		}
		at := len(body)
		emitLoose(int(d.Pos))
		f := g.function(g.names[d.Sym], d.Func, exportName(d.Sym))
		f.Loc, f.NameAt = js.Loc{At: int(d.Pos)}, int(d.NamePos)
		if d.Name != f.Name {
			f.Orig = d.Name
		}
		add(f, blank || len(body) > at, g.describe(FuncDecl, d))
		blank = false
		for _, ti := range after[d] {
			addType(ti)
			blank = true
		}
	}
	emitLoose(-1)

	for _, init := range g.pkg.inits {
		if len(init) == 0 {
			continue
		}
		stmts := g.stmts(init)
		returns := false
		ir.Walk(init, func(n any) bool {
			switch n.(type) {
			case *ir.Func:
				return false
			case *ir.Return:
				returns = true
			}
			return true
		})
		switch {
		case returns:
			stmts = []js.Stmt{js.ExprStmt{X: js.Call{Fun: js.Arrow{Body: stmts}}}}
		case len(declared(init)) > 0:
			stmts = []js.Stmt{js.Block{Body: stmts}}
		}
		for i, s := range stmts {
			add(s, i == 0, Decl{Kind: InitDecl})
		}
	}
	if g.pkg.name == "main" {
		for _, d := range funcs {
			if d.Sym.Name == "main" {
				var call js.Expr = js.Call{Fun: js.Ident{Name: g.names[d.Sym]}}
				if d.Func.Async && g.bundle == nil { // chunks can import from this one
					call = js.Unary{Op: "await", X: call}
				}
				add(js.ExprStmt{X: call}, true, Decl{Kind: InitDecl, Name: "main"})
			}
		}
	}
	for _, d := range modules {
		if d.Sym != nil && exportName(d.Sym) {
			g.exports = append(g.exports, g.names[d.Sym])
		}
	}
	if len(g.exports) > 0 {
		add(js.ExportDecl{Names: g.exports}, true, Decl{Kind: ExportList})
	}
	return body
}

// module generates the module.
func (g *gen) module(paths map[string]string) File {
	m := g.collect()
	g.paths = paths
	dynamic := dynamicPackages(m.everything)
	static := slices.DeleteFunc(g.findImports(m.everything), func(imp string) bool { return slices.Contains(dynamic, imp) })
	g.chooseNames(m, static, dynamic)
	g.nameLocals(m.everything)
	body := g.body(m)
	// Packages that are only imported for what they do when they start.
	for _, imp := range g.effectImports() {
		if !slices.Contains(static, imp) {
			static = append(static, imp)
		}
	}
	slices.Sort(static)

	var out []js.Stmt
	var decls []Decl
	printed := func(s js.Stmt, d Decl) {
		out, decls = append(out, s), append(decls, d)
	}
	for _, imp := range static {
		printed(js.Import{Namespace: g.imports[imp], From: g.importFrom(imp, paths)}, Decl{Kind: ImportDecl, Name: imp, JS: g.imports[imp]})
	}
	for _, d := range m.modules {
		printed(js.Import{Namespace: g.names[d.Sym], From: d.Module}, g.describe(ModuleDecl, d))
	}
	if len(g.polyfills) > 0 {
		names := slices.Sorted(maps.Keys(g.polyfills))
		printed(js.Import{Names: names, From: relative(g.path, g.polyfillPath())}, Decl{Kind: ImportDecl, JS: strings.Join(names, ",")})
	}
	for _, it := range body {
		if it.blank && len(out) > 0 {
			printed(js.Blank{}, Decl{})
		}
		printed(it.stmt, it.decl)
	}
	code, marks, spans := js.Print(out)
	f := File{Path: g.path, Package: g.pkg.path, Code: code}
	addImport := func(pkg string, dynamic bool) {
		i := Import{Package: pkg, Path: paths[pkg], Dynamic: dynamic}
		if s := g.sources[pkg]; s != nil && s.external != "" {
			i.Path = s.external
		} else if pkg == "" {
			i.Path = g.polyfillPath()
		}
		f.Imports = append(f.Imports, i)
	}
	for _, imp := range static {
		addImport(imp, false)
	}
	for _, d := range m.modules {
		f.Imports = append(f.Imports, Import{Path: d.Module})
	}
	if len(g.polyfills) > 0 {
		addImport("", false)
	}
	for _, imp := range dynamic {
		addImport(imp, true)
	}
	if g.cfg.SourceMaps && code != "" {
		f.SourceMap = g.sourceMap(g.path, []*loweredPkg{g.pkg}, marks)
	}
	f.Decls = g.finishDecls(decls, code, f.SourceMap, spans)
	return f
}

// implied returns the globals and polyfills that generating a node adds.
func (g *gen) implied(n any) []string {
	switch n := n.(type) {
	case *ir.Polyfill:
		return []string{n.Name}
	case *ir.IntDiv:
		if g.cfg.Development {
			return []string{"Math", "divisor"}
		}
		return []string{"Math"}
	case *ir.Shift:
		if name := g.shiftPolyfill(n); name != "" {
			return []string{name}
		}
		return []string{"Math"}
	case *ir.Fits32:
		return []string{"int32", "uint32"}
	case *ir.StoredByte:
		return []string{"byte", "Math"}
	case *ir.Replace:
		return []string{"Object"}
	case *ir.ToPtr, *ir.Deref:
		if name := ptrPolyfill(n); name != "" {
			return []string{name}
		}
	case *ir.SetPtr:
		if name := ptrPolyfill(n); name != "" {
			return []string{name}
		}
		return []string{"Object"}
	case *ir.Dyn:
		return []string{"dyn", "Promise"}
	case *ir.Panic:
		return []string{"GoPanic"}
	case *ir.DeferScope:
		if n.Async {
			return []string{"runDefersAsync"}
		}
		return []string{"runDefers"}
	case *ir.Equal:
		return []string{"equal"}
	case *ir.IntRem:
		if g.cfg.Development {
			return []string{"divisor"}
		}
	case *ir.Index:
		if g.cfg.Development && n.Checked {
			return []string{"at"}
		}
	case *ir.Bounded:
		if g.cfg.Development {
			return []string{"at"}
		}
	case *ir.Bits64:
		return g.bits64Polyfills(n)
	case *ir.Append:
		if _, ok := firstElem(n).(*ir.Spread); ok && pushes(n) {
			return []string{"pushAll"}
		}
	case *ir.OmitZero:
		if n.Map {
			return []string{"optionalObject"}
		}
	case *ir.JSArg:
		if g.cfg.Development {
			return []string{"noMaps"}
		}
	case *ir.TypeAssert:
		if g.cfg.Development {
			return []string{"assertType"}
		}
	}
	return nil
}

// helperRoot is the first part of how this module refers to a type's helper.
func (g *gen) helperRoot(ti *ir.TypeInfo, kind string) string {
	name, _, _ := strings.Cut(g.refer(ti.Sym.Pkg, ti.Sym.Name+"_"+kind), ".")
	return name
}

// copyRoots returns the names that copying a value could use.
func (g *gen) copyRoots(t types.Type) []string {
	if a, ok := t.Underlying().(*types.Array); ok {
		return g.copyRoots(a.Elem())
	}
	if !g.copied(t) {
		return nil
	}
	ti := g.typeInfo(t)
	var out []string
	if ti.Sym != nil && ti.NeedCopy {
		out = append(out, g.helperRoot(ti, "copy"))
	}
	if ti.Sym != nil && ti.Emit {
		out = append(out, g.outerName(ti.Sym))
	}
	for f := range g.structType(t).Fields() {
		out = append(out, g.copyRoots(f.Type())...)
	}
	return out
}

// equalRoots returns the names that comparing two structs uses.
func (g *gen) equalRoots(t types.Type) []string {
	if !g.argsMatter(t, true) {
		return []string{g.helperRoot(g.typeInfo(t), "equal")}
	}
	var out []string
	for f := range g.structType(t).Fields() {
		if g.structType(f.Type()) != nil {
			out = append(out, g.equalRoots(f.Type())...)
		}
	}
	return out
}

// outerName is the first part of how this module refers to a name.
func (g *gen) outerName(s *ir.Sym) string {
	name, _, _ := strings.Cut(g.name(s), ".")
	return name
}

// bodies returns every piece of IR that goes in the module.
func (g *gen) bodies(funcs, consts, vars []*ir.Decl, liveTypes []*ir.TypeInfo) []any {
	var out []any
	for _, d := range funcs {
		out = append(out, d.Func)
	}
	for _, d := range slices.Concat(consts, vars) {
		if d.Init != nil {
			out = append(out, d.Init)
		}
	}
	for _, ti := range liveTypes {
		for _, c := range ti.Codecs() {
			if g.pruner.live[c] {
				out = append(out, g.pruner.codecFunc(c))
			}
		}
		for _, f := range ti.Forwarders {
			if f.Keep {
				out = append(out, f.Func)
			}
		}
		if ti.NeedCopy {
			out = append(out, &ir.Copy{X: &ir.LocalRef{Local: &ir.Local{Name: "x"}}, Type: ti.Named})
		}
		if ti.NeedEq {
			out = append(out, &ir.Equal{X: &ir.Null{}, Y: &ir.Null{}, Type: ti, Of: ti.Named})
		}
	}
	for _, body := range g.pkg.inits {
		out = append(out, body)
	}
	return out
}

// findImports returns the packages that the module refers to, sorted, and notes
// which of their names it uses.
func (g *gen) findImports(everything []any) []string {
	found := map[string]bool{}
	g.eachRef(everything, func(pkg, name string) {
		if pkg == g.pkg.path {
			return
		}
		found[pkg] = true
		if g.uses[pkg] == nil {
			g.uses[pkg] = map[string]bool{}
		}
		g.uses[pkg][name] = true
	})
	return slices.Sorted(maps.Keys(found))
}

// eachRef calls ref for each use of a package-level name.
func (g *gen) eachRef(everything []any, ref func(pkg, name string)) {
	var copied func(t types.Type)
	copied = func(t types.Type) {
		ti := g.typeInfo(t)
		if ti.Sym != nil && ti.NeedCopy {
			ref(ti.Sym.Pkg, ti.Sym.Name+"_copy")
		}
		for f := range g.structType(t).Fields() {
			if g.structType(f.Type()) != nil && g.copied(f.Type()) {
				copied(f.Type())
			}
		}
	}
	// If body is set, this includes what is in the function that compares t.
	var compared func(t types.Type, body bool)
	compared = func(t types.Type, body bool) {
		if !g.argsMatter(t, true) {
			ti := g.typeInfo(t)
			ref(ti.Sym.Pkg, ti.Sym.Name+"_equal")
			if !body {
				return
			}
		}
		for f := range g.structType(t).Fields() {
			if g.structType(f.Type()) != nil {
				compared(f.Type(), false)
			}
		}
	}
	for _, n := range everything {
		ir.Walk(n, func(n any) bool {
			switch n := n.(type) {
			case *ir.SymRef:
				if g.inlined(n.Sym) != nil {
					return true
				}
				ref(n.Sym.Pkg, n.Sym.Name)
			case *ir.Construct:
				if n.Type.Emit {
					ref(n.Type.Sym.Pkg, n.Type.Sym.Name)
				}
			case *ir.ToIface:
				if n.Type.Struct == nil && n.Type.Emit {
					ref(n.Type.Sym.Pkg, n.Type.Sym.Name)
				}
			case *ir.TypeTest:
				if n.Type != nil {
					ref(n.Type.Sym.Pkg, n.Type.Sym.Name)
				}
			case *ir.JSON:
				sym := n.Codec().Decl.Sym
				ref(sym.Pkg, sym.Name)
			case *ir.Copy:
				if g.structType(n.Type) != nil {
					copied(n.Type)
				}
			case *ir.Equal:
				compared(n.Of, true)
			}
			return true
		})
	}
}

// classesFor returns the classes that initializing variables could need.
func (g *gen) classesFor(vars []*ir.Decl) map[*ir.TypeInfo]bool {
	out := map[*ir.TypeInfo]bool{}
	seen := map[any]bool{}
	var visit func(n any)
	visit = func(n any) {
		ir.Walk(n, func(n any) bool {
			var ti *ir.TypeInfo
			switch n := n.(type) {
			case *ir.Construct:
				ti = n.Type
			case *ir.ToIface:
				ti = n.Type
			case *ir.TypeTest:
				ti = n.Type
			case *ir.Copy:
				if g.structType(n.Type) != nil {
					ti = g.typeInfo(n.Type)
				}
			case *ir.SymRef:
				// Other packages cannot refer to this one's classes.
				if d := g.pruner.decls[n.Sym]; d != nil && n.Sym.Pkg == g.pkg.path && !seen[d] {
					seen[d] = true
					if d.Func != nil {
						visit(d.Func)
					}
				}
			}
			if ti != nil && ti.Emit && !out[ti] && ti.Sym.Pkg == g.pkg.path {
				out[ti] = true
				for _, f := range ti.Forwarders {
					if f.Keep {
						visit(f.Func)
					}
				}
			}
			return true
		})
	}
	for _, d := range vars {
		visit(d.Init)
	}
	return out
}

func (g *gen) variable(d *ir.Decl, exportName func(*ir.Sym) bool) js.Stmt {
	kind := "const"
	if d.Reassigned {
		kind = "let"
	}
	decl := js.VarDecl{Kind: kind}
	if d.Names != nil {
		items := make([]js.Expr, len(d.Names))
		for i, s := range d.Names {
			if s != nil {
				items[i] = js.Ident{Name: g.names[s]}
				if exportName(s) {
					g.exports = append(g.exports, g.names[s])
				}
			}
		}
		decl.Decls = []js.Declarator{{Target: js.Array{List: js.Args(items...)}, Init: g.expr(d.Init)}}
		return decl
	}
	if d.Sym == nil {
		return js.ExprStmt{X: g.expr(d.Init)}
	}
	init := g.expr(d.Init)
	if id, ok := init.(js.Ident); ok && id.Name == "undefined" {
		init, decl.Kind = nil, "let"
	}
	decl.Decls = []js.Declarator{{Target: js.Ident{Name: g.names[d.Sym]}, Init: init}}
	if exportName(d.Sym) {
		return js.ExportDecl{Decl: decl}
	}
	return decl
}

// exportsHelper reports whether to export a name that Go code cannot refer to
// from other packages, but generated code can. Development builds export all of
// them, so that a module does not depend on what imports it.
func (g *gen) exportsHelper(name string) bool {
	if g.chunk != nil {
		return false // the chunk has one list
	}
	return g.pkg.name != "main" && (g.cfg.Development || g.crossRefs[name])
}

// typeDecls returns the class and helper functions of a type.
func (g *gen) typeDecls(ti *ir.TypeInfo, exportName func(*ir.Sym) bool) []js.Stmt {
	var out []js.Stmt
	if ti.Emit {
		c := js.Class{Name: g.names[ti.Sym], Export: exportName(ti.Sym)}
		if ti.Struct == nil {
			c.Fields = []string{"$v"}
		} else {
			for f := range ti.Struct.Fields() {
				if f.Name() != "_" {
					c.Fields = append(c.Fields, f.Name())
				}
			}
		}
		for _, f := range ti.Forwarders {
			if f.Keep {
				m := g.function(f.Name, f.Func, false)
				c.Methods = append(c.Methods, m)
				for _, sig := range g.pruner.markers(f) {
					c.Methods = append(c.Methods, js.Func{Name: sig, OneLine: true})
				}
			}
		}
		out = append(out, c)
	}
	x := &ir.LocalRef{Local: &ir.Local{Name: "x"}}
	if ti.NeedCopy {
		out = append(out, js.Func{
			Name: g.refer(g.pkg.path, ti.Sym.Name+"_copy"), Params: []js.Param{{Name: "x"}}, OneLine: true, Export: g.exportsHelper(ti.Sym.Name + "_copy"),
			Body: []js.Stmt{js.Return{X: g.copyFields(ti, ti.Struct, x)}},
		})
	}
	if ti.NeedEq {
		out = append(out, js.Func{
			Name: g.refer(g.pkg.path, ti.Sym.Name+"_equal"), Params: []js.Param{{Name: "a"}, {Name: "b"}}, OneLine: true, Export: g.exportsHelper(ti.Sym.Name + "_equal"),
			Body: []js.Stmt{js.Return{X: g.equalFields(ti.Struct, js.Ident{Name: "a"}, js.Ident{Name: "b"})}},
		})
	}
	for _, c := range ti.Codecs() {
		if g.pruner.live[c] {
			out = append(out, g.function(g.names[c.Decl.Sym], g.pruner.codecFunc(c), g.exportsHelper(c.Decl.Sym.Name)))
		}
	}
	for i := range out {
		out[i] = js.StmtWithLoc(out[i], int(ti.Pos))
	}
	return out
}

// findEffects finds which packages do something when they are loaded, other than
// declaring things, or import one that does.
func (p *program) findEffects() {
	p.hasEffects = map[string]bool{}
	for _, pkg := range p.lowered { // imported packages come first
		effects := ownEffects(pkg)
		for _, imp := range pkg.imports {
			effects = effects || p.hasEffects[imp] && !pkg.dynamic[imp]
		}
		p.hasEffects[pkg.path] = effects
	}
}

func ownEffects(pkg *loweredPkg) bool {
	if pkg.external != "" {
		return len(pkg.inits) > 0
	}
	if pkg.std {
		return false
	}
	return slices.ContainsFunc(pkg.inits, func(init []ir.Stmt) bool { return len(init) > 0 }) ||
		slices.ContainsFunc(pkg.decls, func(d *ir.Decl) bool { return d.Func == nil && !d.Pure })
}

// effectImports returns the packages that this one imports and that do something
// when they are loaded.
func (g *gen) effectImports() []string {
	var out []string
	for _, imp := range g.pkg.imports {
		if g.hasEffects[imp] && !g.pkg.dynamic[imp] {
			out = append(out, imp)
		}
	}
	return out
}
