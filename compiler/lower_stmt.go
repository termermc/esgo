package compiler

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strconv"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

func (l *lower) stmts(list []ast.Stmt) {
	var prev ast.Stmt
	for i, s := range list {
		if _, ok := s.(*ast.EmptyStmt); ok {
			continue
		}
		blank := prev != nil && l.blankBetween(prev.End(), s.Pos())
		prev = s
		at := len(l.out)
		var next ast.Stmt
		if i+1 < len(list) {
			next = list[i+1]
		}
		l.stmt(s, next)
		for _, out := range l.out[min(at, len(l.out)):] {
			l.from(out, s)
		}
		if blank && at > 0 && len(l.out) > at {
			l.out = append(l.out[:at:at], append([]ir.Stmt{&ir.Blank{}}, l.out[at:]...)...)
		}
	}
}

// block lowers statements into a new list.
func (l *lower) block(list []ast.Stmt) []ir.Stmt {
	outer := l.out
	l.out = nil
	l.stmts(list)
	body := l.out
	l.out = outer
	return body
}

func (l *lower) stmt(s ast.Stmt, next ast.Stmt) {
	switch s := s.(type) {
	case *ast.ExprStmt:
		l.exprStmt(s)
	case *ast.AssignStmt:
		l.assign(s, next, nil)
	case *ast.DeclStmt:
		l.declStmt(s.Decl.(*ast.GenDecl))
	case *ast.IncDecStmt:
		l.incDec(s)
	case *ast.ReturnStmt:
		l.returnStmt(s)
	case *ast.IfStmt:
		l.ifStmt(s)
	case *ast.ForStmt:
		l.emit(l.forStmt(s))
	case *ast.RangeStmt:
		l.rangeStmt(s, "")
	case *ast.SwitchStmt:
		l.switchStmt(s)
	case *ast.TypeSwitchStmt:
		l.typeSwitch(s)
	case *ast.BlockStmt:
		l.emit(&ir.Block{Body: l.block(s.List)})
	case *ast.BranchStmt:
		if rl := l.fn.rangeLoop; rl != nil {
			if j, ok := rl.jumps[s]; ok && j == jumpOut {
				l.leaveLoop(s)
				return
			} else if ok {
				l.emit(&ir.Return{X: &ir.Lit{Text: strconv.FormatBool(j == jumpContinue)}})
				return
			}
		}
		label := ""
		if s.Label != nil {
			label = s.Label.Name
		}
		switch s.Tok {
		case token.BREAK:
			l.emit(&ir.Branch{Kind: "break", Label: label})
		case token.CONTINUE:
			l.emit(&ir.Branch{Kind: "continue", Label: label})
		case token.GOTO:
			l.unsupported(s, "goto")
		}
	case *ast.LabeledStmt:
		if r, ok := s.Stmt.(*ast.RangeStmt); ok {
			l.rangeStmt(r, s.Label.Name)
			if _, isFunc := core(l.info.TypeOf(r.X)).(*types.Signature); isFunc && l.nativeRange(r) == nil {
				return // it has no loop that could have a label
			}
			last := len(l.out) - 1
			l.out[last] = &ir.Labeled{Label: s.Label.Name, Body: l.out[last]}
			return
		}
		at := len(l.out)
		l.stmt(s.Stmt, next)
		if len(l.out) == at {
			return
		}
		last := len(l.out) - 1
		l.out[last] = &ir.Labeled{Label: s.Label.Name, Body: l.out[last]}
	case *ast.GoStmt:
		l.goStmt(s)
	case *ast.DeferStmt:
		if l.realFn().defers == nil {
			l.unsupported(s, "defer here")
			return
		}
		l.deferredCall(s, false)
	case *ast.SendStmt:
		ch := l.info.TypeOf(s.Chan).Underlying().(*types.Chan)
		l.markAsync(s, "channel send")
		l.emit(&ir.ExprStmt{X: &ir.Await{X: &ir.Call{Fun: &ir.Member{X: l.expr(s.Chan), Name: "send"}, Args: []ir.Expr{l.store(s.Value, ch.Elem())}}}})
	case *ast.SelectStmt:
		l.selectStmt(s)
	default:
		l.unsupported(s, "this statement")
	}
}

func (l *lower) exprStmt(s *ast.ExprStmt) {
	x := ast.Unparen(s.X)
	if call, ok := x.(*ast.CallExpr); ok {
		if e := l.callStmt(call); e != nil {
			l.emitCall(e)
		}
		return
	}
	l.emit(&ir.ExprStmt{X: l.expr(x)})
}

// callStmt lowers a call whose result is not used. It returns nil if nothing is
// left to evaluate, and may emit statements instead of returning an expression.
func (l *lower) callStmt(call *ast.CallExpr) ir.Expr {
	if name := l.builtinName(call); name != "" {
		return l.builtinStmt(call, name)
	}
	if fn := calledFunc(l.info, call); fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == metaPath && fn.Name() == "Push" {
		l.metaPush(call)
		return nil
	}
	l.lastInline = nil
	e := l.call(call, true)
	l.from(e, call)
	if e == nil && l.lastInline != nil {
		// A //js:inline function whose body is an assignment.
		l.emit(l.lastInline)
		l.lastInline = nil
	}
	return e
}

// emitCall emits a call as a statement. Calls to function literals, which come
// from inlining, are replaced with the function's body.
func (l *lower) emitCall(e ir.Expr) {
	if s, ok := l.spliceCall(e, false); ok {
		l.out = append(l.out, s...)
		return
	}
	l.emit(&ir.ExprStmt{X: e})
}

// spliceCall returns the body of a function literal that is called directly. If
// last is set, nothing runs after the call, so the body may return.
func (l *lower) spliceCall(e ir.Expr, last bool) ([]ir.Stmt, bool) {
	call, ok := e.(*ir.Call)
	if !ok {
		return nil, false
	}
	f, ok := call.Fun.(*ir.Func)
	if !ok || f.Async || f.Rest || len(f.Params) != len(call.Args) {
		return nil, false
	}
	if !last {
		returns := false
		ir.Walk(f.Body, func(n any) bool {
			switch n.(type) {
			case *ir.Func:
				return false
			case *ir.Return:
				returns = true
			}
			return true
		})
		if returns {
			return nil, false
		}
	}
	var out []ir.Stmt
	for i, p := range f.Params {
		if countLocal(f.Body, p) == 0 && isPure(call.Args[i]) {
			continue
		}
		out = append(out, &ir.Declare{Locals: []*ir.Local{p}, Inits: []ir.Expr{call.Args[i]}})
	}
	return append(out, f.Body...), true
}

func (l *lower) declStmt(d *ast.GenDecl) {
	for _, spec := range d.Specs {
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			if obj, ok := l.info.Defs[spec.Name].(*types.TypeName); ok && !isInterface(obj.Type()) && !spec.Assign.IsValid() {
				l.useType(obj.Type())
			}
		case *ast.ValueSpec:
			if d.Tok != token.VAR {
				continue // constants are used by value
			}
			if len(spec.Values) > 0 && len(spec.Values) != len(spec.Names) {
				lhs := make([]ast.Expr, len(spec.Names))
				for i, n := range spec.Names {
					lhs[i] = n
				}
				l.tuple(lhs, spec.Values[0], token.DEFINE, nil, nil)
				continue
			}
			decl := &ir.Declare{}
			for i, name := range spec.Names {
				v, _ := l.info.Defs[name].(*types.Var)
				if v == nil || v.Name() == "_" {
					if len(spec.Values) > 0 {
						l.emit(&ir.ExprStmt{X: l.expr(spec.Values[i])})
					}
					continue
				}
				var init ir.Expr
				if len(spec.Values) > 0 {
					init = l.initFor(v, spec.Values[i], spec)
				} else {
					init = l.zero(v.Type(), name)
					l.owned[v] = true
					if _, ok := init.(*ir.Undefined); ok {
						init = nil
					}
				}
				local := l.declare(v)
				if local.Boxed && init == nil {
					init = &ir.Undefined{}
				}
				if init != nil {
					init = l.boxed(local, init)
				} else {
					local.Reassigned = true
				}
				decl.Locals = append(decl.Locals, local)
				decl.Inits = append(decl.Inits, init)
			}
			if len(decl.Locals) > 0 {
				l.emit(decl)
			}
		}
	}
}

// initFor lowers the initial value of a new variable. A struct is not copied if
// neither the variable nor what it came from can be modified while it is used.
func (l *lower) initFor(v *types.Var, e ast.Expr, scope ast.Node) ir.Expr {
	if lit, ok := ast.Unparen(e).(*ast.FuncLit); ok {
		if vi := l.vars[v]; vi != nil && vi.assigns == 0 && !vi.addrTaken {
			key := l.src.path + ".lit$" + itoa(int(lit.Pos()))
			l.funcVars[v] = l.factsFor(key)
			return l.funcLit(lit, false)
		}
	}
	if m, ok := v.Type().Underlying().(*types.Map); ok && m != nil {
		if vi := l.vars[v]; vi != nil && vi.assigns == 0 && !vi.addrTaken && l.newMap(e) {
			l.notNull[v] = true
		}
	}
	if l.copied(v.Type()) {
		if l.canAlias(v, e, scope) {
			l.aliased[v] = true
			if from, direct := rootVar(l.info, e); direct && l.borrowed[from] {
				l.borrowed[v] = true
			}
			return l.convert(e, l.expr(e), v.Type())
		}
		l.owned[v] = true
	}
	return l.store(e, v.Type())
}

func (l *lower) newMap(e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.CompositeLit:
		return true
	case *ast.CallExpr:
		return l.builtinName(e) == "make"
	}
	return false
}

// canAlias reports whether v can share the struct that e refers to.
func (l *lower) canAlias(v *types.Var, e ast.Expr, scope ast.Node) bool {
	vi := l.vars[v]
	if vi == nil || vi.written || vi.addrTaken || vi.assigns > 0 || vi.captured || l.isFresh(e) {
		return false
	}
	if id, ok := ast.Unparen(e).(*ast.Ident); ok {
		if from, ok := l.info.ObjectOf(id).(*types.Var); ok && from.Parent() != l.src.types.Scope() && l.copied(from.Type()) {
			if fi := l.vars[from]; fi != nil && !l.borrowed[from] && !fi.written && !fi.addrTaken && fi.assigns == 0 {
				return true
			}
		}
	}
	// Otherwise, nothing in the function may run code that could modify it. A loop
	// variable is only used in the loop.
	if !l.mayModify(l.fn.node) {
		return true
	}
	if funcBody(l.fn.node) == nil {
		return false
	}
	loop, _ := scope.(*ast.RangeStmt)
	if l.changesPart(e, loop) {
		return false
	}
	for _, c := range l.changesIn(l.fn.node) {
		if (loop == nil || loop.X.End() < c.at && c.at <= loop.End()) && l.affects(l.effectOf(l.fn.node, c), v.Type()) {
			return false
		}
	}
	return true
}

// mayModify reports whether a function calls other functions or assigns fields
// or elements, either of which could modify a struct that is shared.
func (l *lower) mayModify(fn ast.Node) bool {
	modifies := false
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if l.info.Types[n.Fun].IsType() || l.builtinName(n) != "" && l.builtinName(n) != "copy" {
				return true
			}
			if f := calledFunc(l.info, n); f != nil && f.Pkg() != nil && pureStd[f.Pkg().Path()] {
				return true
			}
			modifies = true
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				if _, ok := ast.Unparen(lhs).(*ast.Ident); !ok {
					modifies = true
				}
			}
		case *ast.IncDecStmt:
			if _, ok := ast.Unparen(n.X).(*ast.Ident); !ok {
				modifies = true
			}
		case *ast.UnaryExpr:
			if n.Op == token.ARROW {
				modifies = true
			}
		case *ast.SendStmt:
			modifies = true
		case *ast.RangeStmt:
			if _, ok := core(l.info.TypeOf(n.X)).(*types.Signature); ok {
				modifies = true
			}
		}
		return !modifies
	})
	return modifies
}

// pureStd holds standard packages that never modify a caller's values.
var pureStd = map[string]bool{"strings": true, "strconv": true, "math": true, "errors": true, "cmp": true}

func (l *lower) varRef(v *types.Var) ir.Expr {
	if e, ok := l.subst[v]; ok {
		return e
	}
	if v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
		return &ir.SymRef{Sym: l.varSym(v)}
	}
	local := l.locals[v]
	if local == nil {
		// Whatever lowers the declaration must call declare first. Without an error,
		// the output would use a variable that does not exist.
		l.errorAt(v.Pos(), "internal error: %s is used but was never declared; please report this", v.Name())
		local = l.declare(v)
	}
	if local.Boxed {
		return l.deref(&ir.LocalRef{Local: local}, v.Type())
	}
	return &ir.LocalRef{Local: local}
}

// target lowers the left side of an assignment, except map elements.
func (l *lower) target(e ast.Expr) ir.Expr {
	e = ast.Unparen(e)
	l.checkWrite(e)
	switch e := e.(type) {
	case *ast.Ident:
		v := l.info.ObjectOf(e).(*types.Var)
		x := l.varRef(v)
		if ref, ok := x.(*ir.LocalRef); ok {
			ref.Local.Reassigned = true
		}
		return x
	case *ast.StarExpr:
		return &ir.Member{X: l.expr(e.X), Name: "v"}
	}
	return l.expr(e)
}

// checkWrite reports writes that would behave differently than in Go.
func (l *lower) checkWrite(e ast.Expr) {
	if pkg := l.foreignVar(e); pkg != "" {
		l.errorf(e, "cannot modify variable of package %s", pkg)
	}
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.IndexExpr:
			if t := l.info.TypeOf(x.X); t != nil {
				if _, ok := core(t).(*types.Slice); ok {
					if name, ok := l.subslice(x.X); ok {
						l.errorf(e, "write through subslice%s; use slices.Clone", name)
					}
					l.recordParamWrite(x.X)
					return
				}
				if p, ok := t.Underlying().(*types.Pointer); ok && p != nil {
					return
				}
			}
			e = x.X
		case *ast.SelectorExpr:
			if sel := l.info.Selections[x]; sel == nil || sel.Indirect() {
				return
			}
			e = x.X
		default:
			return
		}
	}
}

// recordParamWrite notes that a function writes to a slice parameter.
func (l *lower) recordParamWrite(e ast.Expr) {
	if id, ok := ast.Unparen(e).(*ast.Ident); ok {
		v, _ := l.info.ObjectOf(id).(*types.Var)
		for ctx := l.fn; ctx != nil && v != nil; ctx = ctx.parent {
			if i, ok := ctx.params[v]; ok {
				l.setInt(ctx.facts.WritesParam, i)
				return
			}
		}
	}
	// It could have the parameter's value.
	ctx := l.fn
	for ctx != nil && ctx.parent != nil {
		ctx = ctx.parent
	}
	for i, same := 0, l.parts.value(e).same; ctx != nil && i < receiverBit; i++ {
		if same&(1<<i) != 0 {
			l.setInt(ctx.facts.WritesParam, i)
		}
	}
}

// subslice reports whether e could share its elements with another slice in Go,
// but not in JavaScript. It also returns text for an error, after a space.
func (l *lower) subslice(e ast.Expr) (string, bool) {
	v := l.parts.value(e)
	if v.at&1 == 0 && v.of == 0 {
		return "", false
	}
	switch e := ast.Unparen(e).(type) {
	case *ast.SliceExpr, *ast.CallExpr:
		return "", true
	case *ast.Ident:
		return " " + e.Name, true
	}
	from := l.fset.Position(v.pos)
	return fmt.Sprintf(" %s (from %s:%d)", types.ExprString(e), filepath.Base(from.Filename), from.Line), true
}

// foreignVar returns the name of the package whose variable e is part of, if it
// is not this one.
func (l *lower) foreignVar(e ast.Expr) string {
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			return l.foreignObj(x)
		case *ast.SelectorExpr:
			if l.info.Selections[x] == nil {
				return l.foreignObj(x.Sel)
			}
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		default:
			return ""
		}
	}
}

func (l *lower) foreignObj(id *ast.Ident) string {
	v, ok := l.info.ObjectOf(id).(*types.Var)
	if !ok || v.IsField() || v.Pkg() == nil || v.Pkg() == l.src.types || v.Parent() != v.Pkg().Scope() {
		return ""
	}
	return v.Pkg().Name()
}

func (l *lower) mapIndex(e ast.Expr) (*ast.IndexExpr, *types.Map) {
	ix, ok := ast.Unparen(e).(*ast.IndexExpr)
	if !ok {
		return nil, nil
	}
	t := l.info.TypeOf(ix.X)
	if t == nil {
		return nil, nil
	}
	m, _ := core(t).(*types.Map)
	if m == nil {
		return nil, nil
	}
	return ix, m
}

// assign lowers an assignment. next is the statement after it, and in is the if
// statement that it initializes, either of which can simplify it.
func (l *lower) assign(s *ast.AssignStmt, next ast.Stmt, in *ast.IfStmt) {
	if s.Tok != token.ASSIGN && s.Tok != token.DEFINE {
		l.opAssign(s)
		return
	}
	if len(s.Lhs) != len(s.Rhs) {
		l.tuple(s.Lhs, s.Rhs[0], s.Tok, next, in)
		return
	}
	if len(s.Lhs) == 1 {
		l.assignOne(s.Lhs[0], s.Rhs[0], s)
		return
	}

	// a, b := x, y with only new variables is a list of declarations.
	allNew := s.Tok == token.DEFINE
	for _, lhs := range s.Lhs {
		id, ok := lhs.(*ast.Ident)
		if !ok || l.info.Defs[id] == nil || id.Name == "_" {
			allNew = false
		}
	}
	if allNew {
		d := &ir.Declare{}
		for i, lhs := range s.Lhs {
			v := l.info.Defs[lhs.(*ast.Ident)].(*types.Var)
			init := l.initFor(v, s.Rhs[i], s)
			d.Inits = append(d.Inits, init)
			d.Locals = append(d.Locals, nil)
		}
		for i, lhs := range s.Lhs {
			v := l.info.Defs[lhs.(*ast.Ident)].(*types.Var)
			d.Locals[i] = l.declare(v)
			d.Inits[i] = l.boxed(d.Locals[i], d.Inits[i])
		}
		l.emit(d)
		return
	}

	values := make([]ir.Expr, len(s.Rhs))
	for i, rhs := range s.Rhs {
		t := l.info.TypeOf(s.Lhs[i])
		if id, ok := s.Lhs[i].(*ast.Ident); ok && id.Name == "_" {
			t = nil
		}
		values[i] = l.store(rhs, t)
	}
	l.assignValues(s.Lhs, &ir.Array{Elems: values}, s.Tok)
}

// assignValues assigns the elements of a tuple.
func (l *lower) assignValues(lhs []ast.Expr, tuple ir.Expr, tok token.Token) {
	order := l.targetOrder(lhs, tok)
	allNew, anyNew, direct := true, false, true
	for _, e := range lhs {
		id, ok := e.(*ast.Ident)
		if ok && id.Name == "_" {
			continue
		}
		if ok && tok == token.DEFINE && l.info.Defs[id] != nil {
			anyNew = true
			if vi := l.vars[l.info.Defs[id].(*types.Var)]; vi != nil && vi.addrTaken {
				direct = false
			}
			continue
		}
		allNew = false
		if ix, _ := l.mapIndex(e); ix != nil || l.keepsIdentity(e) {
			direct = false
		}
	}
	if allNew && direct {
		d := &ir.Destructure{X: tuple}
		for _, e := range lhs {
			id := e.(*ast.Ident)
			if id.Name == "_" {
				d.Locals = append(d.Locals, nil)
				continue
			}
			v := l.info.Defs[id].(*types.Var)
			l.owned[v] = true
			d.Locals = append(d.Locals, l.declare(v))
		}
		l.emit(d)
		return
	}
	if !anyNew && direct && (order == nil || canReorder(tuple)) {
		if order != nil {
			old := lhs
			lhs = make([]ast.Expr, len(old))
			elems := make([]ir.Expr, len(old))
			for i, j := range order {
				lhs[i], elems[i] = old[j], tuple.(*ir.Array).Elems[j]
			}
			tuple = &ir.Array{Elems: elems}
		}
		a := &ir.AssignTuple{X: tuple}
		for _, e := range lhs {
			if id, ok := e.(*ast.Ident); ok && id.Name == "_" {
				a.Targets = append(a.Targets, nil)
				continue
			}
			a.Targets = append(a.Targets, l.target(e))
		}
		l.emit(a)
		return
	}
	// Unpack to temporary variables, then assign each.
	d := &ir.Destructure{X: tuple}
	after := make([]func(), len(lhs))
	for i, e := range lhs {
		id, isIdent := e.(*ast.Ident)
		if isIdent && id.Name == "_" {
			d.Locals = append(d.Locals, nil)
			continue
		}
		if isIdent && tok == token.DEFINE && l.info.Defs[id] != nil {
			v := l.info.Defs[id].(*types.Var)
			l.owned[v] = true
			local := l.declare(v)
			if !local.Boxed {
				d.Locals = append(d.Locals, local)
				continue
			}
			temp := &ir.Local{Name: v.Name(), Pos: v.Pos()}
			d.Locals = append(d.Locals, temp)
			after[i] = func() {
				l.emit(&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{l.boxed(local, &ir.LocalRef{Local: temp})}})
			}
			continue
		}
		temp := &ir.Local{Name: "$v"}
		if isIdent {
			temp.Name = "$" + id.Name
		}
		d.Locals = append(d.Locals, temp)
		after[i] = func() { l.assignTo(e, &ir.LocalRef{Local: temp}) }
	}
	l.emit(d)
	for i := range after {
		if order != nil {
			i = order[i]
		}
		if after[i] != nil {
			after[i]()
		}
	}
}

func canReorder(tuple ir.Expr) bool {
	a, ok := tuple.(*ir.Array)
	return ok && !slices.ContainsFunc(a.Elems, func(x ir.Expr) bool { return !isPure(x) })
}

// targetOrder returns the order to assign targets in, or nil if any works. Go
// evaluates the operands of every target before assigning, but JavaScript does
// not, so in i, s[i] = 1, 2 the variable must go last.
func (l *lower) targetOrder(lhs []ast.Expr, tok token.Token) []int {
	if len(lhs) < 2 {
		return nil
	}
	assigned := map[types.Object]bool{}
	var first, last []int
	var parts []ast.Expr
	for i, e := range lhs {
		e = ast.Unparen(e)
		if id, ok := e.(*ast.Ident); ok {
			last = append(last, i)
			if obj := l.info.ObjectOf(id); obj != nil {
				assigned[obj] = true
			}
			continue
		}
		first = append(first, i)
		parts = append(parts, e)
	}
	needed := false
	for _, e := range parts {
		ast.Inspect(e, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Ident:
				needed = needed || assigned[l.info.ObjectOf(n)]
			case *ast.CallExpr:
				if !l.info.Types[n.Fun].IsType() && l.builtinName(n) != "len" {
					l.unsupported(n, "a call on the left side of an assignment with several targets")
				}
			case *ast.IndexExpr, *ast.SelectorExpr, *ast.StarExpr:
				// An operand that another target could change.
				if x := n.(ast.Expr); x != e && len(parts) > 1 {
					for _, other := range parts {
						if t := l.info.TypeOf(x); other != e && t != nil && types.Identical(t, l.info.TypeOf(other)) {
							l.unsupported(x, "an assignment with several targets that affect each other; use separate statements")
							return false
						}
					}
				}
			}
			return true
		})
	}
	if !needed {
		return nil
	}
	return append(first, last...)
}

// keepsIdentity reports whether assigning to e must replace a struct's contents,
// because pointers to it may exist.
func (l *lower) keepsIdentity(e ast.Expr) bool {
	t := l.info.TypeOf(e)
	if t == nil || l.needsBox(t) && !l.anyPointer(t) {
		return false
	}
	switch e := ast.Unparen(e).(type) {
	case *ast.StarExpr:
		return true
	case *ast.Ident:
		v, ok := l.info.ObjectOf(e).(*types.Var)
		vi := l.vars[v]
		return ok && vi != nil && vi.addrTaken
	case *ast.SelectorExpr, *ast.IndexExpr:
		_, m := l.mapIndex(e)
		// Replacing the contents of a //js:ref struct would change it for
		// everything else that refers to it.
		return m == nil && l.addressed(t) && (l.structType(t) == nil || !l.typeInfo(t).Ref)
	}
	return false
}

// addressed reports whether this package, or one that it imports, takes the
// address of a field or element of type t, so that assigning to one must keep the
// object.
func (l *lower) addressed(t types.Type) bool {
	addressed := l.addrTypes[l.src.path]
	// A type parameter could be any of the types, and the other way around.
	if typeParam(t) != nil {
		return len(addressed) > 0
	}
	return addressed[types.TypeString(t, nil)] || addressed[anyAddressed]
}

// anyAddressed stands for a type parameter in program.addrTypes.
const anyAddressed = "*"

// findAddressed records which types addressed is true for.
func (l *lower) findAddressed() {
	out := map[string]bool{}
	for _, dep := range l.src.imports {
		maps.Copy(out, l.addrTypes[dep])
	}
	for _, f := range l.src.files {
		ast.Inspect(f, func(n ast.Node) bool {
			u, ok := n.(*ast.UnaryExpr)
			if !ok || u.Op != token.AND {
				return true
			}
			switch ast.Unparen(u.X).(type) {
			case *ast.CompositeLit, *ast.Ident: // not a field or element
				return true
			}
			switch t := l.info.TypeOf(u.X); {
			case t == nil:
			case l.anyPointer(t):
				out[anyAddressed] = true
			case !l.needsBox(t):
				out[types.TypeString(t, nil)] = true
			}
			return true
		})
	}
	l.addrTypes[l.src.path] = out
}

// assignTo assigns a lowered value to any target.
func (l *lower) assignTo(lhs ast.Expr, x ir.Expr) {
	if ix, m := l.mapIndex(lhs); ix != nil {
		l.checkMapWrite(ix)
		l.emit(&ir.ExprStmt{X: &ir.Call{Fun: &ir.Member{X: l.expr(ix.X), Name: "set"}, Args: []ir.Expr{l.store(ix.Index, m.Key()), x}}})
		return
	}
	if l.keepsIdentity(lhs) {
		l.checkWrite(lhs)
		target := ast.Unparen(lhs)
		if t := l.info.TypeOf(lhs); typeParam(t) != nil {
			l.emit(&ir.SetPtr{Ptr: l.address(target), X: x, Boxed: l.boxFlag(t)})
			return
		}
		if star, ok := target.(*ast.StarExpr); ok {
			target = star.X
		}
		l.emit(&ir.Replace{Target: l.expr(target), X: x})
		return
	}
	l.emit(&ir.Assign{Op: "=", Target: l.target(lhs), X: x})
}

func (l *lower) checkMapWrite(ix *ast.IndexExpr) {
	if pkg := l.foreignVar(ix); pkg != "" {
		l.errorf(ix, "cannot modify variable of package %s", pkg)
	}
}

func (l *lower) assignOne(lhs, rhs ast.Expr, s *ast.AssignStmt) {
	if id, ok := lhs.(*ast.Ident); ok {
		if id.Name == "_" {
			if x := l.expr(rhs); !isPure(x) {
				l.emit(&ir.ExprStmt{X: x})
			}
			return
		}
		if v, ok := l.info.Defs[id].(*types.Var); ok && s.Tok == token.DEFINE {
			init := l.initFor(v, rhs, s)
			local := l.declare(v)
			l.emit(&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{l.boxed(local, init)}})
			return
		}
	}
	if call, ok := ast.Unparen(rhs).(*ast.CallExpr); ok && l.builtinName(call) == "append" {
		if l.appendTo(lhs, call) {
			return
		}
	}
	if v, direct := rootVar(l.info, lhs); v != nil && direct && l.copied(v.Type()) {
		l.owned[v] = true
	}
	x := l.store(rhs, l.info.TypeOf(lhs))
	if ix, ok := ast.Unparen(lhs).(*ast.IndexExpr); ok && isByte(l.info.TypeOf(ix)) {
		if _, m := l.mapIndex(lhs); m == nil {
			x = l.storedByte(rhs, x, l.info.TypeOf(ix))
		}
	}
	l.assignTo(lhs, x)
}

// here describes a node's position for the variable rules.
func (l *lower) here(n ast.Node) use {
	u := use{pos: n.Pos(), end: n.End(), fn: l.fn.node}
	ast.Inspect(l.fn.node, func(m ast.Node) bool {
		if m == nil || n.Pos() < m.Pos() || n.Pos() >= m.End() {
			return false
		}
		switch m := m.(type) {
		case *ast.ForStmt:
			u.loops = append(u.loops, m)
		case *ast.RangeStmt:
			if n.Pos() >= m.Body.Pos() {
				u.loops = append(u.loops, m)
			}
		}
		return true
	})
	return u
}

// appendTo lowers s = append(s, ...). It reports false if it is another form.
func (l *lower) appendTo(lhs ast.Expr, call *ast.CallExpr) bool {
	if l.fields.canPush(lhs) && l.fields.sameSlice(lhs, call.Args[0]) {
		l.checkWrite(lhs)
		x := l.expr(lhs)
		l.emit(&ir.Append{Target: x, Slice: x, Elems: l.appendArgs(call), Push: true, Owner: l.fieldOwner(lhs)})
		return true
	}
	id, ok := ast.Unparen(lhs).(*ast.Ident)
	if !ok {
		return false
	}
	arg, ok := ast.Unparen(call.Args[0]).(*ast.Ident)
	if !ok || l.info.ObjectOf(arg) != l.info.ObjectOf(id) || l.info.ObjectOf(id) == nil {
		return false
	}
	v := l.info.ObjectOf(id).(*types.Var)
	push := l.vars[v].canPush(l.here(call))
	elems := l.appendArgs(call)
	x := l.varRef(v)
	if ref, ok := x.(*ir.LocalRef); ok && !push {
		ref.Local.Reassigned = true
	}
	l.emit(&ir.Append{Target: x, Slice: x, Elems: elems, Push: push})
	return true
}

func (l *lower) opAssign(s *ast.AssignStmt) {
	lhs, rhs := s.Lhs[0], s.Rhs[0]
	op := s.Tok.String()
	op = op[:len(op)-1]
	t := l.info.TypeOf(lhs)
	value := func(old ir.Expr) ir.Expr {
		if op != "|" && op != "^" {
			old = l.narrowByte(lhs, old)
		}
		if op == "<<" || op == ">>" {
			return l.bitOp(op, old, l.operand(op, rhs), t, l.shiftCount(rhs), s)
		}
		return l.arith(op, old, l.operand(op, rhs), t, s)
	}
	if ix, m := l.mapIndex(lhs); ix != nil {
		l.checkMapWrite(ix)
		target, key := l.mapAndKey(ix, m, true)
		x := value(l.mapElem(target, key, ix, m))
		l.emit(&ir.ExprStmt{X: &ir.Call{Fun: &ir.Member{X: target, Name: "set"}, Args: []ir.Expr{key, x}}})
		return
	}
	target := l.target(lhs)
	if k, isInt := intKindOf(t); isInt && (op == "/" || k.bits != 0 && !k.rune) || op == "%" || bitwise[op] || isComplexOrTypeParam(t) {
		if !l.repeatable(lhs) {
			l.unsupported(s, "this compound assignment")
			return
		}
		x := value(target)
		if b, ok := x.(*ir.Binary); ok && b.X == target && bitwise[b.Op] {
			l.emit(&ir.Assign{Op: b.Op + "=", Target: target, X: b.Y})
			return
		}
		l.emit(&ir.Assign{Op: "=", Target: target, X: x})
		return
	}
	l.emit(&ir.Assign{Op: op + "=", Target: target, X: l.expr(rhs)})
}

// mapAndKey lowers the parts of a map access. If both are needed twice, they are
// put in variables unless evaluating them again is the same.
func (l *lower) mapAndKey(ix *ast.IndexExpr, m *types.Map, twice bool) (x, key ir.Expr) {
	hold := func(e ast.Expr, x ir.Expr, name string) ir.Expr {
		if !twice || l.repeatable(e) {
			return x
		}
		local := &ir.Local{Name: name}
		l.emit(&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{x}})
		return &ir.LocalRef{Local: local}
	}
	x = hold(ix.X, l.expr(ix.X), "$m")
	key = hold(ix.Index, l.store(ix.Index, m.Key()), "$k")
	return x, key
}

// mapElem reads an element that is about to be written. A nil map will throw.
func (l *lower) mapElem(x, key ir.Expr, ix *ast.IndexExpr, m *types.Map) ir.Expr {
	return &ir.Binary{Op: "??", X: &ir.Call{Fun: &ir.Member{X: x, Name: "get"}, Args: []ir.Expr{key}}, Y: l.zero(m.Elem(), ix)}
}

// repeatable reports whether evaluating e twice in a row has the same result and
// no other effect.
func (l *lower) repeatable(e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident, *ast.BasicLit:
		return true
	case *ast.CallExpr:
		// Conversions between string types and between integer types do nothing.
		if l.info.Types[e.Fun].IsType() && l.repeatable(e.Args[0]) {
			to, from := l.info.TypeOf(e), l.info.TypeOf(e.Args[0])
			return isString(to) && isString(from) || isInteger(to) && isInteger(from)
		}
	case *ast.SelectorExpr:
		return l.info.Selections[e] == nil || l.repeatable(e.X)
	case *ast.StarExpr:
		return l.repeatable(e.X)
	case *ast.IndexExpr:
		return l.repeatable(e.X) && l.repeatable(e.Index)
	}
	return false
}

func isComplexOrTypeParam(t types.Type) bool { return typeParam(t) != nil }

func (l *lower) incDec(s *ast.IncDecStmt) {
	if ix, m := l.mapIndex(s.X); ix != nil {
		l.checkMapWrite(ix)
		target, key := l.mapAndKey(ix, m, true)
		var x ir.Expr = &ir.Binary{Op: s.Tok.String()[:1], X: l.mapElem(target, key, ix, m), Y: intLit(1)}
		if k, ok := intKindOf(m.Elem()); ok {
			x = k.wrap(x)
		}
		l.emit(&ir.ExprStmt{X: &ir.Call{Fun: &ir.Member{X: target, Name: "set"}, Args: []ir.Expr{key, x}}})
		return
	}
	target := l.target(s.X)
	if k, ok := intKindOf(l.info.TypeOf(s.X)); ok && k.bits != 0 && !k.rune {
		if !l.repeatable(s.X) {
			l.unsupported(s, "this compound assignment")
			return
		}
		x := &ir.Binary{Op: s.Tok.String()[:1], X: l.narrowByte(s.X, target), Y: intLit(1)}
		l.emit(&ir.Assign{Op: "=", Target: target, X: k.wrap(x)})
		return
	}
	l.emit(&ir.IncDec{Op: s.Tok.String(), X: target})
}

func (l *lower) returnStmt(s *ast.ReturnStmt) {
	ctx := l.realFn()
	results := ctx.sig.Results()
	var x ir.Expr
	switch {
	case ctx.marshal != "":
		x = l.returnJSON(s)
	case ctx.jsArgs != nil:
		if len(s.Results) == 1 && !l.info.Types[s.Results[0]].IsNil() {
			x = l.jsArg(s.Results[0])
		}
	case len(s.Results) == 0:
	case len(s.Results) == 1 && results.Len() == 1:
		x = l.result(s.Results[0], results.At(0).Type())
	case len(s.Results) == 1:
		x = l.forwardResults(s.Results[0], results)
	default:
		elems := make([]ir.Expr, len(s.Results))
		for i, r := range s.Results {
			elems[i] = l.result(r, results.At(i).Type())
		}
		x = &ir.Array{Elems: elems}
	}
	l.returnValue(x, l.fn == ctx && ctx.defers != nil && ast.Stmt(s) == ctx.defers.last)
}

func (l *lower) resultTarget(v *types.Var) ir.Expr {
	x := l.varRef(v)
	if ref, ok := x.(*ir.LocalRef); ok {
		ref.Local.Reassigned = true
	}
	return x
}

// pointedTo reports whether assigning to v must change the object it holds,
// because a pointer to v could be that object.
func (l *lower) pointedTo(v *types.Var) bool {
	vi := l.vars[v]
	return vi != nil && vi.addrTaken && (!l.needsBox(v.Type()) || l.anyPointer(v.Type()))
}

// setResult assigns to a named result.
func (l *lower) setResult(v *types.Var, x ir.Expr) {
	switch {
	case !l.pointedTo(v):
		l.emit(&ir.Assign{Op: "=", Target: l.resultTarget(v), X: x})
	case l.anyPointer(v.Type()):
		l.emit(&ir.SetPtr{Ptr: l.varRef(v).(*ir.Deref).X, X: x, Boxed: l.boxFlag(v.Type())})
	default:
		l.emit(&ir.Replace{Target: l.varRef(v), X: x})
	}
}

// forwardResults lowers return f(), where f has several results.
func (l *lower) forwardResults(e ast.Expr, want *types.Tuple) ir.Expr {
	x := l.expr(e)
	have, ok := l.info.TypeOf(e).(*types.Tuple)
	if !ok {
		return x
	}
	for i := range have.Len() {
		l.checkAsyncMethods(e, have.At(i).Type(), want.At(i).Type())
	}
	for i := range have.Len() {
		if isInterface(want.At(i).Type()) && !isInterface(have.At(i).Type()) {
			d := &ir.Destructure{X: x}
			var elems []ir.Expr
			for j := range have.Len() {
				temp := &ir.Local{Name: "$r" + itoa(j)}
				d.Locals = append(d.Locals, temp)
				elems = append(elems, l.toIface(e, &ir.LocalRef{Local: temp}, have.At(j).Type(), want.At(j).Type()))
			}
			l.emit(d)
			return &ir.Array{Elems: elems}
		}
	}
	return x
}

// result lowers a returned value. A struct that only this function can refer to
// is not copied.
func (l *lower) result(e ast.Expr, t types.Type) ir.Expr {
	if id, ok := ast.Unparen(e).(*ast.Ident); ok && l.copied(t) {
		if v, ok := l.info.ObjectOf(id).(*types.Var); ok && l.owned[v] && !l.aliased[v] {
			if vi := l.vars[v]; vi != nil && !vi.captured && !vi.addrTaken && len(vi.shares) == 0 {
				return l.expr(e)
			}
		}
	}
	if l.fn.parent == nil && l.fn.sig.Results().Len() == 1 {
		// Callers copy the result of a generic function if they need to.
		return l.value(e, t)
	}
	return l.store(e, t)
}

func (l *lower) ifStmt(s *ast.IfStmt) {
	if s.Init != nil {
		// The scope of the initializer becomes the enclosing block. Names that
		// conflict are changed later.
		if a, ok := s.Init.(*ast.AssignStmt); ok {
			l.assign(a, nil, s)
		} else {
			l.stmt(s.Init, nil)
		}
	}
	out := &ir.If{Cond: l.cond(s.Cond)}
	out.Then = l.block(s.Body.List)
	switch e := s.Else.(type) {
	case *ast.BlockStmt:
		out.Else = l.block(e.List)
	case *ast.IfStmt:
		outer := l.out
		l.out = nil
		l.ifStmt(e)
		out.Else = l.out
		l.out = outer
	}
	l.emit(out)
}

func (l *lower) forStmt(s *ast.ForStmt) ir.Stmt {
	out := &ir.For{}
	single := func(s ast.Stmt) ir.Stmt {
		if s == nil {
			return nil
		}
		outer := l.out
		l.out = nil
		l.stmt(s, nil)
		lowered := l.out
		l.out = outer
		if len(lowered) != 1 {
			l.unsupported(s, "this loop clause")
			return nil
		}
		switch lowered[0].(type) {
		case *ir.Declare, *ir.Destructure, *ir.Assign, *ir.IncDec, *ir.ExprStmt, *ir.AssignTuple:
			return lowered[0]
		case *ir.Append:
			return lowered[0]
		}
		l.unsupported(s, "this loop clause")
		return nil
	}
	out.Init = single(s.Init)
	if s.Cond != nil {
		out.Cond = l.cond(s.Cond)
	}
	out.Post = single(s.Post)
	out.Body = l.block(s.Body.List)
	return out
}

func (l *lower) goStmt(s *ast.GoStmt) {
	call := s.Call
	if lit, ok := ast.Unparen(call.Fun).(*ast.FuncLit); ok {
		f := l.funcLit(lit, false)
		f.Async = true
		var args []ir.Expr
		for i, a := range call.Args {
			args = append(args, l.store(a, l.info.TypeOf(lit).(*types.Signature).Params().At(i).Type()))
		}
		l.emit(&ir.ExprStmt{X: &ir.Call{Fun: f, Args: args}})
		return
	}
	l.noAwait = true
	l.calleeAsync = false
	outerOut := l.out
	x := l.callStmt(call)
	l.noAwait = false
	// A value whose type is async could be a sync function, which must not panic here.
	known := l.calleeAsync && l.surelyAsync(call)
	if !known {
		l.out = outerOut // lowered again below
	}
	if known {
		l.emit(&ir.ExprStmt{X: x})
		return
	}
	if !l.holdArgs(call) {
		return
	}
	outer := l.out
	l.out = nil
	l.noAwait = true
	x = l.callStmt(call)
	l.noAwait = false
	if x != nil {
		l.emit(&ir.ExprStmt{X: x})
	}
	f := &ir.Func{Body: l.out, Async: true, OneLine: true}
	l.out = outer
	l.emit(&ir.ExprStmt{X: &ir.Call{Fun: f}})
}

// surelyAsync reports whether a call of an async function returns a promise even if it
// panics, because it is known which function is called.
func (l *lower) surelyAsync(call *ast.CallExpr) bool {
	if fn := calledFunc(l.info, call); fn != nil {
		recv := fn.Signature().Recv()
		return recv == nil || !isInterface(recv.Type())
	}
	id, ok := ast.Unparen(call.Fun).(*ast.Ident)
	if !ok {
		return false
	}
	v, _ := l.info.ObjectOf(id).(*types.Var)
	return l.funcVars[v] != nil && l.funcVars[v].Async
}

// newVar declares a loop variable.
func (l *lower) loopVar(e ast.Expr) (*types.Var, bool) {
	if e == nil {
		return nil, true
	}
	id, ok := e.(*ast.Ident)
	if !ok {
		return nil, false
	}
	if id.Name == "_" {
		return nil, true
	}
	v, ok := l.info.Defs[id].(*types.Var)
	return v, ok
}

func (l *lower) rangeStmt(s *ast.RangeStmt, label string) {
	if s.Tok == token.ASSIGN {
		l.checkAsyncRange(s)
	}
	if native := l.nativeRange(s); native != nil {
		s = native
	}
	key, ok1 := l.loopVar(s.Key)
	value, ok2 := l.loopVar(s.Value)
	if !ok1 || !ok2 {
		// Loop over new variables, and assign them to the existing ones.
		temp := func(e ast.Expr, name string) *types.Var {
			if e == nil {
				return nil
			}
			if id, ok := e.(*ast.Ident); ok && id.Name == "_" {
				return nil
			}
			v := types.NewVar(e.Pos(), l.src.types, name, l.info.TypeOf(e))
			l.rangeAssign = append(l.rangeAssign, func() { l.assignTo(e, l.varRef(v)) })
			return v
		}
		key, value = temp(s.Key, "$k"), temp(s.Value, "$e")
	}
	// loopLocal declares a variable for the loop. If the body needs its own
	// copy, extra statements go at the start of the body.
	var start []ir.Stmt
	loopLocal := func(v *types.Var) *ir.Local {
		vi := l.vars[v]
		if vi != nil && (vi.addrTaken && l.needsBox(v.Type()) || l.copied(v.Type()) && !l.canAlias(v, s.X, s)) {
			local := l.declare(v)
			in := &ir.Local{Name: v.Name(), Pos: v.Pos()}
			var x ir.Expr = &ir.LocalRef{Local: in}
			if l.copied(v.Type()) {
				x = &ir.Copy{X: x, Type: v.Type()}
				l.owned[v] = true
			}
			l.sharedBox(local)
			start = append(start, &ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{l.boxed(local, x)}})
			return in
		}
		if l.copied(v.Type()) {
			l.aliased[v] = true
		}
		return l.declare(v)
	}
	body := func() []ir.Stmt {
		return append(start, l.loopBody(s)...)
	}

	t := l.info.TypeOf(s.X)
	u := core(t)
	if p, ok := u.(*types.Pointer); ok {
		u = p.Elem().Underlying()
	}
	if vi := l.vars[value]; value != nil && isByte(value.Type()) && vi != nil && vi.assigns == 0 && !vi.addrTaken {
		l.byteElems[value] = true
	}
	switch u := u.(type) {
	case *types.Basic:
		if u.Info()&types.IsString != 0 {
			l.rangeString(s, key, value)
			return
		}
		var limit ir.Expr = l.expr(s.X)
		if !l.stable(s.X) {
			n := &ir.Local{Name: "$n"}
			l.emit(&ir.Declare{Locals: []*ir.Local{n}, Inits: []ir.Expr{limit}})
			limit = &ir.LocalRef{Local: n}
		}
		l.countLoop(s, key, limit)
	case *types.Slice, *types.Array:
		x := l.expr(s.X)
		if (key != nil || value != nil) && l.rangedPush(s) {
			x = &ir.Call{Fun: &ir.Member{X: x, Name: "slice"}}
		}
		if _, isArray := t.Underlying().(*types.Array); isArray && value != nil && !l.isFresh(s.X) && l.changesDuring(s) {
			x = &ir.Copy{X: x, Type: t} // Go loops over a copy
		}
		if value == nil && key != nil {
			if !l.stable(s.X) && !l.isLoopStable(s) {
				xs := &ir.Local{Name: "$s"}
				l.emit(&ir.Declare{Locals: []*ir.Local{xs}, Inits: []ir.Expr{x}})
				x = &ir.LocalRef{Local: xs}
			}
			l.countLoop(s, key, &ir.Member{X: x, Name: "length"})
			return
		}
		loop := &ir.ForOf{X: x}
		switch {
		case key != nil:
			loop.Tuple = true
			loop.X = &ir.Call{Fun: &ir.Member{X: x, Name: "entries"}}
			loop.Locals = []*ir.Local{loopLocal(key), loopLocal(value)}
		case value != nil:
			loop.Locals = []*ir.Local{loopLocal(value)}
		default:
			loop.Locals = []*ir.Local{{Name: "_"}}
		}
		loop.Body = body()
		l.emit(loop)
	case *types.Map:
		null := !l.isNotNull(s.X)
		x := l.expr(s.X)
		loop := &ir.ForOf{X: x}
		call := func(name string) {
			loop.X = &ir.Call{Fun: &ir.Member{X: x, Name: name, Optional: null}}
		}
		switch {
		case key != nil && value != nil:
			loop.Tuple = true
			loop.Locals = []*ir.Local{loopLocal(key), loopLocal(value)}
		case key != nil:
			call("keys")
			loop.Locals = []*ir.Local{loopLocal(key)}
		case value != nil:
			call("values")
			loop.Locals = []*ir.Local{loopLocal(value)}
		default:
			call("keys")
			loop.Locals = []*ir.Local{{Name: "_"}}
		}
		if null {
			loop.X = &ir.Binary{Op: "??", X: loop.X, Y: &ir.Array{}}
		}
		loop.Body = body()
		l.emit(loop)
	case *types.Chan:
		l.markAsync(s, "channel receive")
		loop := &ir.ForOf{X: l.expr(s.X), Await: true}
		if key != nil {
			loop.Locals = []*ir.Local{loopLocal(key)}
		} else {
			loop.Locals = []*ir.Local{{Name: "_"}}
		}
		loop.Body = body()
		l.emit(loop)
	case *types.Signature:
		l.rangeFunc(s, key, value, label)
	default:
		l.unsupported(s, "ranging over "+l.typeName(t))
	}
}

// changesDuring reports whether a loop's body could modify the array it ranges
// over.
func (l *lower) changesDuring(s *ast.RangeStmt) bool {
	if v, _ := rootVar(l.info, s.X); v != nil && v.Parent() != l.src.types.Scope() {
		vi := l.vars[v]
		return vi != nil && (vi.written || vi.addrTaken || vi.assigns > 0)
	}
	return l.mayModify(s.Body)
}

// loopBody lowers the body of a range loop.
func (l *lower) loopBody(s *ast.RangeStmt) []ir.Stmt {
	assign := l.rangeAssign
	l.rangeAssign = nil
	outer := l.out
	l.out = nil
	for _, f := range assign {
		f()
	}
	first := l.out
	l.out = outer
	return append(first, l.block(s.Body.List)...)
}

// isLoopStable reports whether a ranged slice variable is not assigned at all.
func (l *lower) isLoopStable(s *ast.RangeStmt) bool {
	id, ok := ast.Unparen(s.X).(*ast.Ident)
	if !ok {
		return false
	}
	v, _ := l.info.ObjectOf(id).(*types.Var)
	vi := l.vars[v]
	if vi == nil || vi.assigns > 0 || vi.addrTaken || vi.captured {
		return false
	}
	appends := false
	ast.Inspect(s.Body, func(n ast.Node) bool {
		if a, ok := n.(*ast.Ident); ok && l.info.ObjectOf(a) == v {
			appends = true
		}
		return true
	})
	if !appends {
		return true
	}
	// Reading elements is fine. Anything assigned was ruled out above, except
	// appending.
	found := false
	ast.Inspect(s.Body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && l.builtinName(call) == "append" {
			if a, ok := ast.Unparen(call.Args[0]).(*ast.Ident); ok && l.info.ObjectOf(a) == v {
				found = true
			}
		}
		return true
	})
	return !found
}

// countLoop emits for (let i = 0; i < limit; i++).
func (l *lower) countLoop(s *ast.RangeStmt, key *types.Var, limit ir.Expr) {
	counter := &ir.Local{Name: "$i", Reassigned: true}
	var start []ir.Stmt
	if key != nil {
		if vi := l.vars[key]; vi != nil && (vi.assigns > 0 || vi.addrTaken) {
			// Changing the variable must not affect the loop.
			local := l.declare(key)
			start = append(start, &ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{l.boxed(local, &ir.LocalRef{Local: counter})}})
		} else {
			counter = l.declare(key)
			counter.Reassigned = true
		}
	}
	l.emit(&ir.For{
		Init: &ir.Declare{Locals: []*ir.Local{counter}, Inits: []ir.Expr{&ir.Lit{Text: "0"}}},
		Cond: &ir.Binary{Op: "<", X: &ir.LocalRef{Local: counter}, Y: limit},
		Post: &ir.IncDec{Op: "++", X: &ir.LocalRef{Local: counter}},
		Body: append(start, l.loopBody(s)...),
	})
}

// rangeString loops over the characters of a string. Indices count UTF-16 units.
func (l *lower) rangeString(s *ast.RangeStmt, key, value *types.Var) {
	c := &ir.Local{Name: "$c"}
	loop := &ir.ForOf{Locals: []*ir.Local{c}, X: l.expr(s.X)}
	if key != nil {
		pos := &ir.Local{Name: "$pos", Reassigned: true}
		l.emit(&ir.Declare{Locals: []*ir.Local{pos}, Inits: []ir.Expr{&ir.Lit{Text: "0"}}})
		local := l.declare(key)
		loop.Body = append(loop.Body,
			&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{l.boxed(local, &ir.LocalRef{Local: pos})}},
			&ir.Assign{Op: "+=", Target: &ir.LocalRef{Local: pos}, X: &ir.Member{X: &ir.LocalRef{Local: c}, Name: "length"}})
	}
	if value != nil {
		local := l.declare(value)
		x := &ir.Call{Fun: &ir.Member{X: &ir.LocalRef{Local: c}, Name: "codePointAt"}, Args: []ir.Expr{&ir.Lit{Text: "0"}}}
		loop.Body = append(loop.Body, &ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{l.boxed(local, x)}})
	}
	loop.Body = append(loop.Body, l.loopBody(s)...)
	l.emit(loop)
}

// breaksOut reports whether a clause contains a break for its own switch.
func breaksOut(body []ast.Stmt) bool {
	found := false
	for _, s := range body {
		ast.Inspect(s, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt, *ast.FuncLit:
				return false
			case *ast.BranchStmt:
				if n.Tok == token.BREAK && n.Label == nil || n.Tok == token.FALLTHROUGH {
					found = true
				}
			}
			return true
		})
	}
	return found
}

func (l *lower) switchStmt(s *ast.SwitchStmt) {
	if s.Init != nil {
		l.stmt(s.Init, nil)
	}
	native := s.Tag != nil
	if native {
		t := l.info.TypeOf(s.Tag)
		native = !isInterface(t) && l.structType(t) == nil && !l.copied(t) && typeParam(t) == nil
		for _, c := range s.Body.List {
			for _, e := range c.(*ast.CaseClause).List {
				native = native && !l.info.Types[e].IsNil()
			}
		}
	}
	breaks := false
	for _, c := range s.Body.List {
		breaks = breaks || breaksOut(c.(*ast.CaseClause).Body)
	}
	var tag ir.Expr
	var tagType types.Type
	if s.Tag != nil {
		tag, tagType = l.expr(s.Tag), l.info.TypeOf(s.Tag)
		if !native && !isSimpleRef(tag) {
			local := &ir.Local{Name: "$tag"}
			l.emit(&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{tag}})
			tag = &ir.LocalRef{Local: local}
		}
	}
	test := func(e ast.Expr) ir.Expr {
		if s.Tag == nil {
			return l.cond(e)
		}
		return l.equal(tag, tagType, l.expr(e), l.info.TypeOf(e), l.info.Types[e].IsNil(), e)
	}
	if !native && !breaks {
		var chain, last *ir.If
		var def []ir.Stmt
		for _, c := range s.Body.List {
			c := c.(*ast.CaseClause)
			body := l.block(c.Body)
			if c.List == nil {
				def = body
				continue
			}
			link := &ir.If{Cond: l.anyOf(c.List, test), Then: body}
			if chain == nil {
				chain = link
			} else {
				last.Else = []ir.Stmt{link}
			}
			last = link
		}
		switch {
		case chain != nil:
			last.Else = def
			l.emit(chain)
		case def != nil:
			l.emit(&ir.Block{Body: def})
		}
		return
	}
	out := &ir.Switch{Tag: tag}
	if !native {
		out.Tag = &ir.Lit{Text: "true"}
	}
	for _, clause := range s.Body.List {
		clause := clause.(*ast.CaseClause)
		c := &ir.Case{}
		for _, e := range clause.List {
			if native {
				c.Values = append(c.Values, l.convert(e, l.expr(e), tagType))
			} else {
				c.Values = append(c.Values, test(e))
			}
		}
		if n := len(clause.Body); n > 0 {
			if b, ok := clause.Body[n-1].(*ast.BranchStmt); ok && b.Tok == token.FALLTHROUGH {
				c.Fallthrough = true
			}
		}
		c.Body = l.block(clause.Body)
		out.Cases = append(out.Cases, c)
	}
	l.emit(out)
}

func (l *lower) anyOf(list []ast.Expr, test func(ast.Expr) ir.Expr) ir.Expr {
	var x ir.Expr
	for _, e := range list {
		if t := test(e); x == nil {
			x = t
		} else {
			x = &ir.Binary{Op: "||", X: x, Y: t}
		}
	}
	return x
}

func isSimpleRef(x ir.Expr) bool {
	_, ok := x.(*ir.LocalRef)
	return ok
}

func (l *lower) typeSwitch(s *ast.TypeSwitchStmt) {
	if s.Init != nil {
		l.stmt(s.Init, nil)
	}
	var assert *ast.TypeAssertExpr
	switch a := s.Assign.(type) {
	case *ast.ExprStmt:
		assert = ast.Unparen(a.X).(*ast.TypeAssertExpr)
	case *ast.AssignStmt:
		assert = ast.Unparen(a.Rhs[0]).(*ast.TypeAssertExpr)
	}
	x := l.expr(assert.X)
	if !isSimpleRef(x) || !l.stable(assert.X) && !l.unchangedIn(assert.X, s.Body) {
		local := &ir.Local{Name: "$x"}
		l.emit(&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{x}})
		x = &ir.LocalRef{Local: local}
	}
	breaks := false
	for _, c := range s.Body.List {
		breaks = breaks || breaksOut(c.(*ast.CaseClause).Body)
	}
	clause := func(c *ast.CaseClause) (ir.Expr, []ir.Stmt) {
		var test ir.Expr
		if c.List != nil {
			test = l.anyOf(c.List, func(e ast.Expr) ir.Expr {
				if l.info.Types[e].IsNil() {
					return &ir.Binary{Op: "==", X: x, Y: &ir.Null{}}
				}
				return l.typeTest(x, l.info.TypeOf(e), e)
			})
		}
		outer := l.out
		l.out = nil
		if v, ok := l.info.Implicits[c].(*types.Var); ok {
			value := x
			if len(c.List) == 1 && !l.info.Types[c.List[0]].IsNil() {
				value = l.unwrap(x, l.info.TypeOf(c.List[0]))
			}
			vi := l.vars[v]
			switch {
			case vi == nil || len(vi.uses) == 0:
			case vi.assigns == 0 && !vi.written && !vi.addrTaken && isSimpleRef(value):
				l.subst[v] = value
			default:
				if l.copied(v.Type()) {
					value = &ir.Copy{X: value, Type: v.Type()}
				}
				local := l.declare(v)
				l.sharedBox(local)
				l.emit(&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{l.boxed(local, value)}})
			}
		}
		l.stmts(c.Body)
		body := l.out
		l.out = outer
		return test, body
	}
	if !breaks {
		var chain, last *ir.If
		var def []ir.Stmt
		for _, c := range s.Body.List {
			test, body := clause(c.(*ast.CaseClause))
			if test == nil {
				def = body
				continue
			}
			link := &ir.If{Cond: test, Then: body}
			if chain == nil {
				chain = link
			} else {
				last.Else = []ir.Stmt{link}
			}
			last = link
		}
		if chain != nil {
			last.Else = def
			l.emit(chain)
		} else if def != nil {
			l.emit(&ir.Block{Body: def})
		}
		return
	}
	out := &ir.Switch{Tag: &ir.Lit{Text: "true"}}
	for _, c := range s.Body.List {
		test, body := clause(c.(*ast.CaseClause))
		cs := &ir.Case{Body: body}
		if test != nil {
			cs.Values = []ir.Expr{test}
		}
		out.Cases = append(out.Cases, cs)
	}
	l.emit(out)
}

// tuple lowers a, b = x, where x is a call or a comma-ok expression.
func (l *lower) tuple(lhs []ast.Expr, rhs ast.Expr, tok token.Token, next ast.Stmt, in *ast.IfStmt) {
	rhs = ast.Unparen(rhs)
	l.checkAsyncAssign(lhs, l.info.TypeOf(rhs))
	defined := func(i int) *types.Var {
		id, ok := lhs[i].(*ast.Ident)
		if !ok || id.Name == "_" || tok != token.DEFINE {
			return nil
		}
		v, _ := l.info.Defs[id].(*types.Var)
		return v
	}
	blank := func(i int) bool {
		id, ok := lhs[i].(*ast.Ident)
		return ok && id.Name == "_"
	}

	var value, has ir.Expr
	var zero func() ir.Expr // called only if needed, since it can add a hidden argument
	var guarded, oneLookup bool
	switch e := rhs.(type) {
	case *ast.CallExpr:
		x := l.expr(e)
		// Results that become interfaces must be converted.
		if t, ok := l.info.TypeOf(e).(*types.Tuple); ok {
			for i := range t.Len() {
				if lt := l.info.TypeOf(lhs[i]); !blank(i) && defined(i) == nil && lt != nil && isInterface(lt) && !isInterface(t.At(i).Type()) {
					l.unsupported(lhs[i], "converting one of several results to an interface")
				}
			}
		}
		l.assignValues(lhs, x, tok)
		return
	case *ast.UnaryExpr: // v, ok := <-ch
		l.markAsync(e, "channel receive")
		l.assignValues(lhs, &ir.Await{X: &ir.Call{Fun: &ir.Member{X: l.expr(e.X), Name: "recv"}}}, tok)
		return
	case *ast.IndexExpr:
		m := core(l.info.TypeOf(e.X)).(*types.Map)
		x, key := l.mapAndKey(e, m, !blank(0) && !blank(1))
		null := !l.isNotNull(e.X)
		value = &ir.Call{Fun: &ir.Member{X: x, Name: "get", Optional: null}, Args: []ir.Expr{key}}
		has = &ir.Call{Fun: &ir.Member{X: x, Name: "has", Optional: null}, Args: []ir.Expr{key}}
		zero = func() ir.Expr { return l.zero(m.Elem(), e) }
		if l.copied(m.Elem()) {
			if v := defined(0); v == nil || !l.canAlias(v, e, nil) {
				if v == nil || l.vars[v] == nil || l.vars[v].written || l.vars[v].addrTaken {
					value = &ir.Copy{X: value, Type: m.Elem()}
				}
			}
			if v := defined(0); v != nil {
				l.aliased[v] = true
			}
		}
		if null {
			has = &ir.Binary{Op: "??", X: has, Y: &ir.Lit{Text: "false"}}
		}
		oneLookup = neverUndefined(m.Elem())
	case *ast.TypeAssertExpr:
		t := l.info.TypeOf(e.Type)
		x := l.expr(e.X)
		if !isSimpleRef(x) || !l.stable(e.X) && (in == nil || !l.unchangedIn(e.X, in)) {
			local := &ir.Local{Name: "$x"}
			l.emit(&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{x}})
			x = &ir.LocalRef{Local: local}
		}
		has = l.typeTest(x, t, e.Type)
		value = l.unwrap(x, t)
		zero = func() ir.Expr { return l.zero(t, e) }
		if l.copied(t) {
			if v := defined(0); v == nil || l.vars[v] == nil || l.vars[v].written || l.vars[v].addrTaken {
				value = &ir.Copy{X: value, Type: t}
			} else {
				l.aliased[v] = true
			}
		}
		guarded = true
	default:
		l.unsupported(rhs, "this assignment")
		return
	}

	okVar, v := defined(1), defined(0)
	unused := func(v *types.Var) bool { return l.vars[v] == nil || len(l.vars[v].uses) == 0 }

	// The value does not need a zero if it is only used when ok is true.
	onlyIfOK := v != nil && okVar != nil && l.onlyIfOK(v, okVar, next, in)

	// if v, ok := x.(T); ok { ... } needs no variables at all if x cannot change.
	if in != nil && okVar != nil && l.usesIn(okVar, in.Cond) == 1 && l.usesOf(okVar) == 1 {
		aliasable := false
		if v != nil && guarded && onlyIfOK && isSimpleRef(value) {
			vi := l.vars[v]
			aliasable = vi.assigns == 0 && !vi.written && !vi.addrTaken
		}
		if blank(0) || v != nil && unused(v) || aliasable {
			if aliasable {
				l.subst[v] = value
			}
			if b, ok := has.(*ir.Binary); ok && b.Op == "??" {
				has = b.X // undefined is false in a condition
			}
			l.subst[okVar] = has
			return
		}
	}

	if (blank(0) || v != nil && unused(v)) && (okVar != nil || blank(1)) {
		if okVar == nil {
			return
		}
		local := l.declare(okVar)
		l.emit(&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{l.boxed(local, has)}})
		return
	}
	full := value
	if m, ok := value.(*ir.Member); ok && guarded && onlyIfOK {
		m.Optional = true // unwrapping happens before the check
	}
	if !onlyIfOK {
		zero := zero()
		_, noZero := zero.(*ir.Undefined)
		_, isCopy := value.(*ir.Copy)
		switch {
		case noZero && !isCopy:
		case guarded || isCopy:
			full = &ir.Cond{Test: has, A: value, B: zero}
		default:
			full = &ir.Binary{Op: "??", X: value, Y: zero}
		}
	}
	if v != nil && (okVar != nil || blank(1)) {
		d := &ir.Declare{}
		add := func(v *types.Var, x ir.Expr) {
			local := l.declare(v)
			l.sharedBox(local)
			d.Locals = append(d.Locals, local)
			d.Inits = append(d.Inits, l.boxed(local, x))
		}
		if l.copied(v.Type()) && !l.aliased[v] {
			l.owned[v] = true
		}
		// ok goes first if the value is computed from the same test.
		add(v, full)
		if local := d.Locals[0]; oneLookup && full == value && okVar != nil && !local.Boxed && d.Inits[0] == value {
			has = &ir.Binary{Op: "!==", X: &ir.LocalRef{Local: local}, Y: &ir.Undefined{}}
			if in != nil && l.usesIn(okVar, in.Cond) == 1 && l.usesOf(okVar) == 1 {
				l.subst[okVar] = has
				l.emit(d)
				return
			}
		}
		if okVar != nil {
			add(okVar, has)
		}
		l.emit(d)
		return
	}
	if get, ok := value.(*ir.Call); ok && oneLookup && !blank(0) && !blank(1) {
		local := &ir.Local{Name: "$v"}
		l.emit(&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{get}})
		has = &ir.Binary{Op: "!==", X: &ir.LocalRef{Local: local}, Y: &ir.Undefined{}}
		full = &ir.Binary{Op: "??", X: &ir.LocalRef{Local: local}, Y: zero()}
	}
	l.assignValues(lhs, &ir.Array{Elems: []ir.Expr{full, has}}, tok)
}

// neverUndefined reports whether a value of type t in a map cannot be undefined,
// so that a missing one is known by that.
func neverUndefined(t types.Type) bool {
	if typeParam(t) != nil {
		return false
	}
	if n := namedType(t); n != nil && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "syscall/js" {
		return false
	}
	switch t.Underlying().(type) {
	case *types.Basic, *types.Struct, *types.Slice, *types.Array:
		return true
	}
	return false
}

// unchangedIn reports whether nothing in n can change a variable, so that
// reading it again there has the same result.
func (l *lower) unchangedIn(e ast.Expr, n ast.Node) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	v, _ := l.info.ObjectOf(id).(*types.Var)
	vi := l.vars[v]
	if vi == nil || vi.addrTaken || vi.captured || v.Parent() == l.src.types.Scope() {
		return false
	}
	same := true
	check := func(e ast.Expr) {
		if id, ok := e.(*ast.Ident); ok && l.info.ObjectOf(id) == v {
			same = false
		}
	}
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				check(ast.Unparen(lhs))
			}
		case *ast.IncDecStmt:
			check(ast.Unparen(n.X))
		case *ast.RangeStmt:
			check(n.Key)
			check(n.Value)
		}
		return same
	})
	return same
}

func (l *lower) usesOf(v *types.Var) int { return len(l.vars[v].uses) }

func (l *lower) usesIn(v *types.Var, n ast.Node) int {
	if n == nil || l.vars[v] == nil {
		return 0
	}
	count := 0
	for _, u := range l.vars[v].uses {
		if n.Pos() <= u.pos && u.pos < n.End() {
			count++
		}
	}
	return count
}

// onlyIfOK reports whether v is only used when ok is true: either both are set
// in an if statement whose condition starts with ok, or the next statement
// leaves the block if ok is false.
func (l *lower) onlyIfOK(v, ok *types.Var, next ast.Stmt, in *ast.IfStmt) bool {
	if l.vars[v] == nil || l.vars[ok] == nil || l.vars[ok].assigns > 0 || l.vars[ok].addrTaken || l.vars[v].addrTaken {
		return false
	}
	isOK := func(e ast.Expr) bool {
		id, isIdent := ast.Unparen(e).(*ast.Ident)
		return isIdent && l.info.ObjectOf(id) == ok
	}
	if in == nil {
		if s, isIf := next.(*ast.IfStmt); isIf && s.Init == nil {
			if not, isNot := ast.Unparen(s.Cond).(*ast.UnaryExpr); isNot && not.Op == token.NOT && isOK(not.X) {
				return l.usesIn(v, s) == 0 && s.Else == nil && terminates(s.Body)
			}
			if isOK(s.Cond) {
				return l.usesIn(v, s.Body) == l.usesOf(v)
			}
		}
		return false
	}
	cond := ast.Unparen(in.Cond)
	for {
		b, isBinary := cond.(*ast.BinaryExpr)
		if !isBinary || b.Op != token.LAND {
			break
		}
		cond = ast.Unparen(b.X)
	}
	return isOK(cond) && l.usesIn(v, in.Cond)+l.usesIn(v, in.Body) == l.usesOf(v)
}

// terminates reports whether a block ends by leaving the enclosing one.
func terminates(b *ast.BlockStmt) bool {
	if len(b.List) == 0 {
		return false
	}
	switch s := b.List[len(b.List)-1].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BranchStmt:
		return s.Tok == token.CONTINUE || s.Tok == token.BREAK
	case *ast.ExprStmt:
		call, ok := s.X.(*ast.CallExpr)
		if !ok {
			return false
		}
		id, ok := call.Fun.(*ast.Ident)
		return ok && id.Name == "panic"
	}
	return false
}
