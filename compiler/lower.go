package compiler

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

// lower turns the typed Go of one package into IR.
type lower struct {
	*program
	src     *source
	info    *types.Info
	vars    varInfos
	pkg     *loweredPkg
	quiet   bool // errors are not reported, because the package is not compiled
	changed bool // a fact changed, so the package must be lowered again

	locals    map[*types.Var]*ir.Local
	varOf     map[*ir.Local]*types.Var
	subst     map[types.Object]ir.Expr
	aliased   map[*types.Var]bool // structs that share another variable's value
	owned     map[*types.Var]bool // struct variables that hold their own copy
	borrowed  map[*types.Var]bool // struct parameters that are the caller's own value
	funcVars  map[*types.Var]*funcFacts
	tasks     map[*types.Var]bool // parameters that can be async functions
	byteElems map[*types.Var]bool // bytes that come from a slice or array
	fields    *fieldInfo
	parts     *partInfo
	notNull   map[*types.Var]bool  // maps that are never nil
	held      map[ast.Expr]ir.Expr // expressions that were already evaluated
	fn        *funcCtx
	methods   map[string][]*funcFacts // of all types in the package, by name
	out       []ir.Stmt
	lines     map[*token.File]map[int]bool // lines that comments cover
	// noAwait makes calls return promises, for go statements. calleeAsync is set
	// if the last call was to an async function.
	noAwait, calleeAsync bool
	rangeAssign          []func() // assignments for the start of the next loop
	lastInline           ir.Stmt  // set when a call was inlined as a statement
	// codecs holds the JSON codecs that are being created together, and needsMore is set if
	// one of them turned out to need more about its type arguments.
	codecs    map[*ir.Codec]bool
	needsMore bool
}

// funcCtx is the function being lowered.
type funcCtx struct {
	parent  *funcCtx
	node    ast.Node
	name    string
	facts   *funcFacts
	sync    bool
	sig     *types.Signature
	results []*types.Var // named results
	params  map[*types.Var]int
	tparams []*types.TypeParam // of the outermost function
	hidden  map[hiddenArg]*ir.Local
	codec   bool   // for the codec of a struct
	marshal string // see marshalVersion
	defers  *deferCtx
	state   *ir.Local // panic state, in a deferred function that recovers
	jsArgs  *jsArgs
	inline  bool
	waits   map[ast.Node]string // what the function waits for
	// rangeLoop is set for the body of a loop over an iterator function.
	rangeLoop *rangeLoop
}

type deferCtx struct {
	list   *ir.Local
	scope  *ir.DeferScope
	last   ast.Stmt   // the last statement of the function
	result *ir.Local  // holds an unnamed result
	sync   []*ir.Func // deferred calls that do not wait
}

// jsArgs describes the parameters of a js.FuncOf callback.
type jsArgs struct {
	args   *types.Var
	params []*ir.Local
}

func (l *lower) errorf(n ast.Node, format string, args ...any) {
	if !l.quiet {
		l.program.errorf(n.Pos(), format, args...)
	}
}

func (l *lower) errorAt(pos token.Pos, format string, args ...any) {
	if !l.quiet {
		l.program.errorf(pos, format, args...)
	}
}

func (l *lower) unsupported(n ast.Node, what string) ir.Expr {
	l.errorf(n, "%s is not supported yet", what)
	return &ir.Undefined{}
}

// lowerPackage lowers a package until its facts stop changing.
func (p *program) lowerPackage(s *source, codecs []*ir.JSON) (*loweredPkg, error) {
	vars := analyzeVars(s.info, s.files)
	fields := analyzeFields(s, vars)
	parts := p.analyzeSubslices(s, fields)
	a := &lower{program: p, src: s, info: s.info, vars: vars, fields: fields}
	a.analyzeEffects()
	a.analyzeTasks()
	for pass := 0; ; pass++ {
		if pass > 50 {
			return nil, fmt.Errorf("esgo: %s did not converge", s.path)
		}
		diags := len(p.diags)
		l := &lower{
			program: p, src: s, info: s.info, vars: vars, fields: fields, parts: parts, quiet: s.external != "",
			pkg:    &loweredPkg{source: s, origins: p.newOrigins(s)},
			locals: map[*types.Var]*ir.Local{}, varOf: map[*ir.Local]*types.Var{}, subst: map[types.Object]ir.Expr{},
			aliased: map[*types.Var]bool{}, owned: map[*types.Var]bool{}, borrowed: map[*types.Var]bool{}, funcVars: map[*types.Var]*funcFacts{},
			byteElems: map[*types.Var]bool{}, notNull: map[*types.Var]bool{}, held: map[ast.Expr]ir.Expr{},
			lines: map[*token.File]map[int]bool{}, methods: a.methods, tasks: a.tasks,
		}
		l.lowerFiles()
		l.checkDynamic()
		if !l.changed {
			// Packages that are not lowered again still use these.
			l.quiet = true
			l.fn = &funcCtx{name: "codec", facts: &funcFacts{Hidden: map[hiddenArg]bool{}}}
			for _, n := range codecs {
				if !n.Type.Stale && n.Type.Struct != nil {
					l.codec(&ir.Codec{V1: n.V1}, n.Type.Named, n.Encode, nil)
				}
			}
			l.pkg.findRefs()
			return l.pkg, nil
		}
		p.diags = p.diags[:diags]
	}
}

func (l *lower) set(m map[hiddenArg]bool, h hiddenArg) {
	if !m[h] {
		m[h] = true
		l.changed = true
	}
}

func (l *lower) setInt(m map[int]bool, i int) {
	if !m[i] {
		m[i] = true
		l.changed = true
	}
}

func (l *lower) lowerFiles() {
	l.findAddressed()
	for _, f := range l.src.files {
		covered := map[int]bool{}
		for _, g := range f.Comments {
			for i := l.line(g.Pos()); i <= l.line(g.End()); i++ {
				covered[i] = true
			}
		}
		for _, r := range l.src.removed {
			if f.FileStart <= r.from && r.from < f.FileEnd {
				for i := l.line(r.from); i <= l.line(r.to); i++ {
					covered[i] = true
				}
			}
		}
		l.lines[l.fset.File(f.Pos())] = covered
		if !l.cfg.JSONv1 {
			for _, spec := range f.Imports {
				if spec.Path.Value == `"encoding/json"` {
					l.errorf(spec, "encoding/json is not enabled; use encoding/json/v2, or enable it with -jsonv1 or Config.JSONv1")
				}
			}
		}
		l.checkMapKeys(f)
	}

	// Package variables, in initialization order.
	seen := map[*types.Var]bool{}
	for _, init := range l.info.InitOrder {
		for _, v := range init.Lhs {
			seen[v] = true
		}
		l.lowerVarInit(init)
	}
	var tail token.Pos
	for _, f := range l.src.files {
		tail = token.NoPos
		for _, d := range f.Decls {
			blank := tail.IsValid() && l.blankBetween(tail, d.Pos())
			tail = d.End()
			switch d := d.(type) {
			case *ast.FuncDecl:
				l.lowerFuncDecl(d, blank)
			case *ast.GenDecl:
				l.lowerGenDecl(d, blank, seen)
			}
		}
	}
}

func (l *lower) checkMapKeys(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		if m, ok := n.(*ast.MapType); ok {
			if t := l.info.TypeOf(m.Key); t != nil && typeParam(t) == nil {
				l.checkMapKey(m, t)
			}
		}
		return true
	})
}

func (l *lower) checkMapKey(n ast.Node, t types.Type) {
	if _, isArray := t.Underlying().(*types.Array); isArray {
		l.errorf(n, "array %s cannot be a map key", l.typeName(t))
	} else if l.structType(t) != nil {
		l.errorf(n, "struct %s cannot be a map key", l.typeName(t))
	}
}

func (l *lower) typeName(t types.Type) string {
	return types.TypeString(t, func(p *types.Package) string {
		if p == l.src.types {
			return ""
		}
		return p.Name()
	})
}

func (l *lower) line(pos token.Pos) int { return l.fset.Position(pos).Line }

// blankBetween reports whether the source has an empty line between two positions.
func (l *lower) blankBetween(a, b token.Pos) bool {
	covered := l.lines[l.fset.File(a)]
	for i := l.line(a) + 1; i < l.line(b); i++ {
		if !covered[i] {
			return true
		}
	}
	return false
}

func (l *lower) lowerVarInit(init *types.Initializer) {
	d := &ir.Decl{Pos: init.Rhs.Pos(), NamePos: init.Lhs[0].Pos(), Line: l.line(init.Rhs.Pos())}
	l.fn = &funcCtx{name: "init", facts: l.factsFor(l.src.path + ".init$vars")}
	l.out = nil
	if call, ok := ast.Unparen(init.Rhs).(*ast.CallExpr); ok && l.isMeta(call, "Import") {
		l.importModule(call, init.Lhs[0], d)
		return
	}
	if len(init.Lhs) == 1 {
		v := init.Lhs[0]
		d.Init = l.store(init.Rhs, v.Type())
		if v.Name() != "_" {
			d.Sym = l.varSym(v)
		}
		d.Reassigned = l.reassigned(v)
	} else {
		d.Init = l.tupleValue(init.Rhs)
		if have, ok := l.info.TypeOf(init.Rhs).(*types.Tuple); ok {
			for i, v := range init.Lhs {
				if v.Name() != "_" {
					l.checkAsyncMethods(init.Rhs, have.At(i).Type(), v.Type())
				}
			}
		}
		for _, v := range init.Lhs {
			if v.Name() == "_" {
				d.Names = append(d.Names, nil)
				continue
			}
			d.Names = append(d.Names, l.varSym(v))
			d.Reassigned = d.Reassigned || l.reassigned(v)
		}
	}
	if len(l.out) > 0 || l.fn.facts.Async {
		l.errorf(init.Rhs, "this package variable initializer is not supported yet")
	}
	d.Pure = isHarmless(d.Init)
	l.pkg.decls = append(l.pkg.decls, d)
}

// importModule lowers var v = meta.Import(path), which becomes an import statement.
func (l *lower) importModule(call *ast.CallExpr, v *types.Var, d *ir.Decl) {
	value := l.info.Types[call.Args[0]].Value
	switch {
	case value == nil:
		l.errorf(call.Args[0], "the path in meta.Import must be a constant")
		return
	case constant.StringVal(value) == "":
		l.errorf(call.Args[0], "the path in meta.Import is empty")
		return
	case !types.Identical(v.Type(), l.info.TypeOf(call)):
		l.errorf(call, "a variable for meta.Import must have the type meta.Value")
		return
	case l.reassigned(v):
		l.errorf(call, "%s holds a module, so it cannot be changed", v.Name())
		return
	}
	d.Module = constant.StringVal(value)
	if v.Name() != "_" {
		d.Sym = l.varSym(v)
	}
	l.pkg.decls = append(l.pkg.decls, d)
}

// isMeta reports whether call calls a function of the meta package.
func (l *lower) isMeta(call *ast.CallExpr, name string) bool {
	fn := calledFunc(l.info, call)
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == metaPath && fn.Name() == name
}

// reassigned reports whether a package variable might be assigned.
func (l *lower) reassigned(v *types.Var) bool {
	vi := l.vars[v]
	return vi != nil && (vi.assigns > 0 || vi.appended || vi.addrTaken)
}

func (l *lower) varSym(v *types.Var) *ir.Sym {
	return l.sym(v.Pkg().Path(), v.Name(), ir.SymVar, v.Exported())
}

func (l *lower) lowerGenDecl(d *ast.GenDecl, blank bool, seen map[*types.Var]bool) {
	tail := token.NoPos
	for _, spec := range d.Specs {
		if tail.IsValid() {
			blank = l.blankBetween(tail, spec.Pos())
		}
		tail = spec.End()
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			if spec.Assign.IsValid() {
				continue
			}
			if obj, ok := l.info.Defs[spec.Name].(*types.TypeName); ok && !isInterface(obj.Type()) {
				l.useType(obj.Type())
			}
		case *ast.ValueSpec:
			if l.embed(d, spec, blank) {
				continue
			}
			for _, name := range spec.Names {
				switch obj := l.info.Defs[name].(type) {
				case *types.Const:
					if b, ok := obj.Type().Underlying().(*types.Basic); name.Name == "_" || ok && b.Info()&types.IsComplex != 0 {
						continue
					}
					l.pkg.decls = append(l.pkg.decls, &ir.Decl{
						Sym: l.sym(l.src.path, obj.Name(), ir.SymConst, obj.Exported()), Pos: name.Pos(), NamePos: name.Pos(), Line: l.line(name.Pos()),
						Init: l.constant(obj.Val(), obj.Type()), Pure: true, BlankBefore: blank,
					})
				case *types.Var:
					if !seen[obj] && name.Name != "_" {
						l.fn = &funcCtx{name: "init", facts: l.factsFor(l.src.path + ".init$vars")}
						l.pkg.decls = append(l.pkg.decls, &ir.Decl{
							Sym: l.varSym(obj), Pos: name.Pos(), NamePos: name.Pos(), Line: l.line(name.Pos()),
							Init: l.zero(obj.Type(), name), Pure: true, BlankBefore: blank,
							Reassigned: l.reassigned(obj), Zero: true,
						})
					}
				}
			}
		}
	}
}

func (l *lower) lowerFuncDecl(d *ast.FuncDecl, blank bool) {
	fn, _ := l.info.Defs[d.Name].(*types.Func)
	if fn == nil {
		return
	}
	key := funcKey(fn)
	isInit := d.Recv == nil && d.Name.Name == "init"
	if isInit {
		key += fmt.Sprint(d.Pos())
	}
	facts := l.factsFor(key)
	if l.hasDirective(key, "async") && !facts.Async {
		facts.Async = true
		l.changed = true
	}
	if d.Body == nil {
		if !l.hasDirective(key, "polyfill") {
			l.errorf(d, "function %s has no body", d.Name.Name)
		} else if !hasPolyfill(d.Name.Name) {
			l.errorf(d, "esgo has no polyfill named %s", d.Name.Name)
		}
		return
	}
	sig := fn.Signature()
	ctx := &funcCtx{
		node: d, name: displayName(l.src, fn), facts: facts, sig: sig,
		sync: l.hasDirective(key, "sync"), inline: l.hasDirective(key, "inline"),
		hidden: map[hiddenArg]*ir.Local{}, params: map[*types.Var]int{},
	}
	for tp := range sig.RecvTypeParams().TypeParams() {
		ctx.tparams = append(ctx.tparams, tp)
	}
	for tp := range sig.TypeParams().TypeParams() {
		ctx.tparams = append(ctx.tparams, tp)
	}
	// Give every hidden argument that is known to be needed a parameter.
	hidden := ctx.addHidden()
	l.fn = nil
	ctx.marshal = l.marshalVersion(d, fn)
	if has := facts.ToJSON != nil; has != (ctx.marshal != "") {
		facts.ToJSON = nil
		if !has {
			facts.ToJSON = l.sym(l.src.path, recvNamed(fn).Obj().Name()+"_toJSON", ir.SymFunc, false)
		}
		l.changed = true
	}
	f := l.function(ctx, d.Recv, d.Type, d.Body, hidden)
	l.findKept(ctx)
	l.findHeld(ctx, f)
	if l.hasDirective(key, "readonly") {
		if how, pos := breaksReadonly(facts); how != "" {
			var at ast.Node = d
			if pos.IsValid() {
				at = &ast.Ident{NamePos: pos}
			}
			l.errorf(at, "//js:readonly function %s %s", ctx.name, how)
		}
	}
	if isInit {
		l.pkg.inits = append(l.pkg.inits, f.Body)
		if f.Async {
			l.errorf(d, "an async init function is not supported yet")
		}
		return
	}
	f.Body = returnPointer(f.Body)
	if ctx.marshal != "" {
		l.wrapJSON(d, fn, ctx, f, blank)
		return
	}
	if ctx.inline {
		l.setInline(d, facts, f)
	} else {
		l.autoInline(facts, f)
	}
	if d.Name.Name == "_" {
		return
	}
	l.pkg.decls = append(l.pkg.decls, &ir.Decl{Sym: l.funcSym(fn), Name: ctx.name, Type: sig, NamePos: d.Name.Pos(), Pos: d.Pos(), Line: l.line(d.Pos()), Func: f, BlankBefore: blank})
}

func displayName(s *source, fn *types.Func) string {
	name := fn.Name()
	if n := recvNamed(fn); n != nil {
		name = n.Obj().Name() + "." + name
	}
	if fn.Pkg() != nil && fn.Pkg() != s.types {
		name = fn.Pkg().Name() + "." + name
	}
	return name
}

// setInline records the body of a //js:inline function.
func (l *lower) setInline(d *ast.FuncDecl, facts *funcFacts, f *ir.Func) {
	body := &inlineBody{params: f.Params, rest: f.Rest}
	stmts := slices.DeleteFunc(slices.Clone(f.Body), func(s ir.Stmt) bool { _, ok := s.(*ir.Blank); return ok })
	ok := len(stmts) == 1
	if ok {
		if ret, isReturn := stmts[0].(*ir.Return); isReturn {
			// This is a copy, since the function itself is simplified later.
			if ok = ret.X != nil; ok {
				body.result = ir.Clone(ret.X, nil)
			}
		} else if e, isExpr := stmts[0].(*ir.ExprStmt); isExpr {
			body.stmt = ir.Clone(e, nil).(ir.Stmt)
		} else if a, isAssign := stmts[0].(*ir.Assign); isAssign {
			body.stmt = ir.Clone(a, nil).(ir.Stmt)
		} else if a, isSet := stmts[0].(*ir.SetPtr); isSet {
			body.stmt = ir.Clone(a, nil).(ir.Stmt)
		} else {
			ok = false
		}
	}
	if !ok {
		l.errorf(d, "//js:inline functions must have one simple statement")
		return
	}
	if facts.Inline == nil {
		l.changed = true
	}
	facts.Inline = body
}

// function lowers the parameters and body of a function.
func (l *lower) function(ctx *funcCtx, recv *ast.FieldList, typ *ast.FuncType, block *ast.BlockStmt, hidden []*ir.Local) *ir.Func {
	outer, outerOut := l.fn, l.out
	ctx.parent = outer
	l.fn, l.out = ctx, nil
	defer func() { l.fn, l.out = outer, outerOut }()

	f := &ir.Func{OneLine: l.line(block.Lbrace) == l.line(block.Rbrace)}
	var fields []*ast.Field
	if recv != nil {
		fields = append(fields, recv.List...)
	}
	fields = append(fields, typ.Params.List...)
	index := 0
	for _, field := range fields {
		names := field.Names
		if len(names) == 0 {
			names = []*ast.Ident{nil}
		}
		for _, name := range names {
			var v *types.Var
			if name != nil {
				v, _ = l.info.Defs[name].(*types.Var)
			}
			if v == nil || v.Name() == "_" {
				f.Params = append(f.Params, &ir.Local{Name: "_"})
			} else {
				f.Params = append(f.Params, l.param(v))
				if recv == nil || index > 0 {
					ctx.params[v] = index
					if recv != nil {
						ctx.params[v]--
					}
				}
			}
			index++
		}
	}
	if ctx.sig.Variadic() {
		f.Rest = true
		n := len(f.Params)
		rest := f.Params[n-1]
		f.Params = append(append(f.Params[:n-1:n-1], hidden...), rest)
	} else {
		f.Params = append(f.Params, hidden...)
	}

	// Named results are ordinary variables, unless the names are only for
	// documentation.
	usesResults := false
	inspectFunc(block, func(n ast.Node) {
		switch n := n.(type) {
		case *ast.ReturnStmt:
			usesResults = usesResults || len(n.Results) == 0
		case *ast.DeferStmt:
			usesResults = true
		}
	})
	if typ.Results != nil {
		for _, field := range typ.Results.List {
			for _, name := range field.Names {
				if v, ok := l.info.Defs[name].(*types.Var); ok && l.vars[v] != nil && (len(l.vars[v].uses) > 0 || l.vars[v].assigns > 0) {
					usesResults = true
				}
			}
		}
	}
	if typ.Results != nil && usesResults {
		for _, field := range typ.Results.List {
			for _, name := range field.Names {
				v, _ := l.info.Defs[name].(*types.Var)
				if v == nil || v.Name() == "_" {
					v = types.NewVar(name.Pos(), l.src.types, "$result", l.info.TypeOf(field.Type))
				}
				ctx.results = append(ctx.results, v)
				local := l.declare(v)
				l.owned[v] = true
				l.emit(&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{l.boxed(local, l.zero(v.Type(), name))}})
			}
		}
	}
	l.functionBody(ctx, block)
	if len(ctx.waits) > 0 {
		(&lockCheck{l: l, waits: ctx.waits}).list(block.List, map[lockKey]*heldLock{})
	}
	f.Body = l.out
	f.Async = ctx.facts.Async
	return f
}

// param declares a parameter, and copies or boxes it if the function needs that.
func (l *lower) param(v *types.Var) *ir.Local {
	local := l.declare(v)
	vi := l.vars[v]
	if vi == nil {
		return local
	}
	if local.Boxed {
		// The parameter itself gets another name, and the box takes this one.
		in := &ir.Local{Name: local.Name, Pos: local.Pos}
		l.emit(&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{l.boxed(local, &ir.LocalRef{Local: in})}})
		return in
	}
	if !l.copied(v.Type()) {
		return local
	}
	// A nested function could outlive the call, and see the caller change it.
	if vi.written || vi.addrTaken || vi.captured || l.seesChanges(v) {
		local.Reassigned = true
		l.owned[v] = true
		l.emit(&ir.Assign{Op: "=", Target: &ir.LocalRef{Local: local}, X: &ir.Copy{X: &ir.LocalRef{Local: local}, Type: v.Type()}})
	} else {
		l.borrowed[v] = true
	}
	return local
}

func (l *lower) declare(v *types.Var) *ir.Local {
	local := &ir.Local{Name: v.Name(), Pos: v.Pos()}
	if vi := l.vars[v]; vi != nil && vi.addrTaken {
		local.Boxed = l.needsBox(v.Type())
	}
	l.locals[v] = local
	l.varOf[local] = v
	return local
}

// needsBox reports whether pointers to variables of type t need a box. Structs
// and arrays are JavaScript objects, which can be pointed to directly.
func (l *lower) needsBox(t types.Type) bool {
	if typeParam(t) != nil {
		return true
	}
	if _, ok := t.Underlying().(*types.Array); ok {
		return false
	}
	return l.structType(t) == nil
}

func (l *lower) boxed(local *ir.Local, x ir.Expr) ir.Expr {
	if local.Boxed {
		return l.toPtr(x, l.varOf[local].Type())
	}
	return x
}

func (l *lower) emit(s ir.Stmt) { l.out = append(l.out, s) }

// functionBody lowers the statements of a function, including its defers.
func (l *lower) functionBody(ctx *funcCtx, block *ast.BlockStmt) {
	var defers []*ast.DeferStmt
	inspectFunc(block, func(n ast.Node) {
		if d, ok := n.(*ast.DeferStmt); ok {
			defers = append(defers, d)
		}
	})
	if len(defers) == 0 {
		l.stmts(block.List)
		return
	}
	if at := slices.Index(block.List, ast.Stmt(defers[0])); len(defers) == 1 && at >= 0 && l.simpleDefer(ctx, defers[0]) {
		l.stmts(block.List[:at])
		finally := l.deferredCall(defers[0], true)
		outer := l.out
		l.out = nil
		l.stmts(block.List[at+1:])
		l.out = append(outer, &ir.TryFinally{Body: l.out, Finally: finally})
		return
	}

	scope := &ir.DeferScope{Defers: &ir.Local{Name: "$defers"}, State: &ir.Local{Name: "$panic", Reassigned: true}}
	ctx.defers = &deferCtx{scope: scope, list: scope.Defers, last: block.List[len(block.List)-1]}
	var result ir.Expr
	switch {
	case len(ctx.results) > 0:
		result = l.resultRefs(ctx)
	case ctx.sig.Results().Len() > 0:
		local := &ir.Local{Name: "$result", Reassigned: true}
		ctx.defers.result = local
		var zeros []ir.Expr
		for v := range ctx.sig.Results().Variables() {
			zeros = append(zeros, l.zero(v.Type(), block))
		}
		init := zeros[0]
		if len(zeros) > 1 {
			init = &ir.Array{Elems: zeros}
		}
		l.emit(&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{init}})
		result = &ir.LocalRef{Local: local}
	}
	outer := l.out
	l.out = nil
	l.stmts(block.List)
	scope.Body = l.out
	if scope.Async {
		// Only what waits may return something, in case that is a promise.
		for _, f := range ctx.defers.sync {
			for i, s := range f.Body {
				if ret, ok := s.(*ir.Return); ok {
					f.Body[i] = &ir.ExprStmt{X: ret.X}
				}
			}
		}
	}
	l.out = append(outer, scope)
	if result != nil {
		l.emit(&ir.Return{X: result})
	}
}

// inspectFunc calls f for each node in a function, but not in nested ones.
func inspectFunc(n ast.Node, f func(ast.Node)) {
	ast.Inspect(n, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		if n != nil {
			f(n)
		}
		return true
	})
}

func (l *lower) resultRefs(ctx *funcCtx) ir.Expr {
	refs := make([]ir.Expr, len(ctx.results))
	for i, v := range ctx.results {
		refs[i] = l.varRef(v)
	}
	if len(refs) == 1 {
		return refs[0]
	}
	return &ir.Array{Elems: refs}
}

// simpleDefer reports whether a function's only defer can be a finally block:
// it must not recover or change the function's results.
func (l *lower) simpleDefer(ctx *funcCtx, d *ast.DeferStmt) bool {
	simple := len(ctx.results) == 0
	ast.Inspect(d, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if id, ok := call.Fun.(*ast.Ident); ok {
				if b, ok := l.info.Uses[id].(*types.Builtin); ok && b.Name() == "recover" {
					simple = false
				}
			}
		}
		return true
	})
	return simple
}

// deferredCall lowers a defer statement. Its arguments are evaluated now. If
// final is set, it returns the statements for a finally block. Otherwise, it
// emits a statement that adds the call to the list of deferred calls.
func (l *lower) deferredCall(d *ast.DeferStmt, final bool) []ir.Stmt {
	call := d.Call
	push := func(f *ir.Func) {
		l.emit(&ir.ExprStmt{X: &ir.Call{Fun: &ir.Member{X: &ir.LocalRef{Local: l.realFn().defers.list}, Name: "push"}, Args: []ir.Expr{f}}})
	}
	capture := func(f func()) []ir.Stmt {
		outer := l.out
		l.out = nil
		f()
		body := l.out
		l.out = outer
		return body
	}
	if lit, ok := ast.Unparen(call.Fun).(*ast.FuncLit); ok && len(call.Args) == 0 {
		if final {
			returns := false
			inspectFunc(lit.Body, func(n ast.Node) {
				if _, ok := n.(*ast.ReturnStmt); ok {
					returns = true
				}
			})
			if !returns {
				return capture(func() { l.stmts(lit.Body.List) })
			}
		}
		f := l.funcLit(lit, true)
		if final {
			return capture(func() { l.emit(&ir.ExprStmt{X: l.awaitIf(&ir.Call{Fun: f}, f.Async, call)}) })
		}
		if f.Async {
			l.markAsync(call, "literal")
			l.realFn().defers.scope.Async = true
		}
		push(f)
		return nil
	}
	if fn := calledFunc(l.info, call); fn != nil && l.factsFor(funcKey(fn)).CallsRecover {
		l.unsupported(d, "recovering in a named function")
	}
	if !l.holdArgs(call) {
		return nil
	}
	f := &ir.Func{OneLine: true}
	f.Body = capture(func() {
		x := l.callStmt(call)
		if x == nil {
			return
		}
		if final {
			l.emit(&ir.ExprStmt{X: x})
			return
		}
		defers := l.realFn().defers
		if a, ok := x.(*ir.Await); ok {
			x = a.X // runDefersAsync waits for it
			defers.scope.Async = true
		} else {
			defers.sync = append(defers.sync, f)
		}
		l.emit(&ir.Return{X: x})
	})
	if final {
		return f.Body
	}
	push(f)
	return nil
}

// holdArgs evaluates the function, receiver, and arguments of a call that runs later,
// by putting any that could change in variables. It reports false if it cannot.
func (l *lower) holdArgs(call *ast.CallExpr) bool {
	hold := func(e ast.Expr) {
		x := l.store(e, nil)
		local := &ir.Local{Name: "$a"}
		l.emit(&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{x}})
		l.held[ast.Unparen(e)] = &ir.LocalRef{Local: local}
	}
	if fun := ast.Unparen(call.Fun); calledFunc(l.info, call) == nil {
		// A function value, which can come from any expression.
		if !l.stable(fun) && l.builtinName(call) == "" {
			hold(fun)
		}
	} else if fun, ok := withoutTypeArgs(l.info, fun).(*ast.SelectorExpr); ok {
		sel := l.info.Selections[fun]
		if sel != nil && sel.Kind() == types.MethodVal && !l.stable(fun.X) && !l.holdRecv(fun, sel, hold) {
			return false
		}
	}
	for _, arg := range call.Args {
		if isTuple(l.info.TypeOf(arg)) {
			l.unsupported(arg, "passing several results to a call that runs later")
			return false
		}
		if tv := l.info.Types[arg]; !tv.IsType() && !l.stable(arg) {
			hold(arg)
		}
	}
	return true
}

// holdRecv evaluates the receiver of a method call that runs later.
func (l *lower) holdRecv(fun *ast.SelectorExpr, sel *types.Selection, hold func(ast.Expr)) bool {
	if fn := sel.Obj().(*types.Func); !isInterface(sel.Recv()) {
		_, isPtr := deref(sel.Recv())
		if _, ptrRecv := deref(fn.Signature().Recv().Type()); ptrRecv && !isPtr {
			// The receiver is the address of a variable, which does not change.
			if !l.stableObject(fun.X) {
				l.unsupported(fun.X, "deferring a method on part of a value that could change; use a function literal")
				return false
			}
			return true
		}
	}
	hold(fun.X)
	return true
}

// stable reports whether e has the same value whenever it is evaluated.
func (l *lower) stable(e ast.Expr) bool {
	e = ast.Unparen(e)
	if l.info.Types[e].Value != nil || l.info.Types[e].IsNil() {
		return true
	}
	switch e := e.(type) {
	case *ast.Ident:
		switch obj := l.info.ObjectOf(e).(type) {
		case *types.Var:
			vi := l.vars[obj]
			if obj.Parent() == l.src.types.Scope() {
				return vi == nil || vi.assigns == 0 && !vi.addrTaken
			}
			// Changing a struct's fields does not matter if it is a pointer.
			if l.copied(obj.Type()) {
				return vi == nil || vi.assigns == 0 && !vi.written && !vi.addrTaken
			}
			return vi == nil || vi.assigns == 0 && !vi.addrTaken && !l.selfAppended(obj)
		case *types.Func:
			return true
		}
	case *ast.FuncLit:
		return true
	case *ast.UnaryExpr:
		if id, ok := ast.Unparen(e.X).(*ast.Ident); ok && e.Op == token.AND {
			_, isVar := l.info.ObjectOf(id).(*types.Var)
			return isVar
		}
	}
	return false
}

func (l *lower) selfAppended(v *types.Var) bool {
	vi := l.vars[v]
	return vi != nil && vi.appended
}

// markAsync records that the current function awaits something.
func (l *lower) markAsync(n ast.Node, callee string) {
	if l.fn.rangeLoop != nil {
		l.unsupported(n, "waiting inside a loop over an iterator function")
		return
	}
	if l.fn.sync {
		l.errorf(n, "sync function %s calls async function %s", l.fn.name, callee)
	}
	if l.fn.waits == nil {
		l.fn.waits = map[ast.Node]string{}
	}
	l.fn.waits[n] = callee
	if !l.fn.facts.Async {
		l.fn.facts.Async = true
		l.changed = true
	}
}

func (l *lower) awaitIf(x ir.Expr, async bool, n *ast.CallExpr) ir.Expr {
	if !async || l.noAwait {
		return x
	}
	name := "literal"
	if fn := calledFunc(l.info, n); fn != nil {
		name = displayName(l.src, fn)
	} else if id, ok := ast.Unparen(n.Fun).(*ast.Ident); ok {
		name = id.Name
	}
	l.markAsync(n, name)
	return &ir.Await{X: x}
}

// addHidden returns parameters for the hidden arguments that are known to be needed.
func (ctx *funcCtx) addHidden() []*ir.Local {
	var out []*ir.Local
	for _, h := range sortedHidden(ctx.facts.Hidden) {
		local := &ir.Local{Name: ctx.tparams[h.param].Obj().Name() + "_" + h.label()}
		ctx.hidden[h] = local
		out = append(out, local)
	}
	return out
}

// hiddenLocal returns the parameter for a hidden argument about tp.
func (l *lower) hiddenLocal(tp *types.TypeParam, kind, method string) ir.Expr {
	ctx := l.fn
	for ctx != nil {
		if i := slices.Index(ctx.tparams, tp); i >= 0 {
			h := hiddenArg{i, kind, method}
			if kind == "zero" {
				h = zeroArg(ctx.facts.Hidden, i)
			}
			if !ctx.codec {
				l.set(ctx.facts.Hidden, h)
			} else if !ctx.facts.Hidden[h] {
				ctx.facts.Hidden[h] = true
				l.needsMore = true
			}
			local := ctx.hidden[h]
			if local == nil {
				local = &ir.Local{Name: "$pending"}
				ctx.hidden[h] = local
			}
			return &ir.LocalRef{Local: local}
		}
		ctx = ctx.parent
	}
	return &ir.Undefined{}
}

func (l *lower) tparamIndex(t types.Type) (*funcFacts, int) {
	tp := typeParam(t)
	for ctx := l.fn; ctx != nil && tp != nil; ctx = ctx.parent {
		if i := slices.Index(ctx.tparams, tp); i >= 0 {
			return ctx.facts, i
		}
	}
	return nil, -1
}

// funcLit lowers a function literal.
func (l *lower) funcLit(lit *ast.FuncLit, deferred bool) *ir.Func {
	sig := l.info.TypeOf(lit).(*types.Signature)
	key := fmt.Sprintf("%s.lit$%d", l.src.path, lit.Pos())
	ctx := &funcCtx{node: lit, name: "literal", facts: l.factsFor(key), sig: sig, params: map[*types.Var]int{}}
	if deferred {
		recovers := false
		inspectFunc(lit.Body, func(n ast.Node) {
			if call, ok := n.(*ast.CallExpr); ok {
				if id, ok := call.Fun.(*ast.Ident); ok {
					if b, ok := l.info.Uses[id].(*types.Builtin); ok && b.Name() == "recover" {
						recovers = true
					}
				}
			}
		})
		if recovers {
			ctx.state = &ir.Local{Name: "$p"}
		}
	}
	f := l.function(ctx, nil, lit.Type, lit.Body, nil)
	if ctx.state != nil {
		f.Params = append([]*ir.Local{ctx.state}, f.Params...)
	}
	return f
}
