package compiler

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strconv"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

func itoa(i int) string { return strconv.Itoa(i) }

// bitwise holds the operators that JavaScript limits to 32 bits.
var bitwise = map[string]bool{"&": true, "|": true, "^": true, "<<": true, ">>": true, "&^": true}

// expr lowers an expression, without copying its value.
func (l *lower) expr(e ast.Expr) ir.Expr {
	x := l.exprAt(e)
	l.from(x, e)
	return x
}

func (l *lower) exprAt(e ast.Expr) ir.Expr {
	e = ast.Unparen(e)
	if x := l.held[e]; x != nil {
		return x
	}
	tv := l.info.Types[e]
	if tv.IsNil() {
		return &ir.Null{} // convert changes this if it is a slice
	}
	if tv.Value != nil {
		if b, ok := tv.Type.Underlying().(*types.Basic); ok && b.Info()&types.IsComplex != 0 {
			return l.unsupported(e, "complex numbers")
		}
		if c := l.constRef(e); c != nil {
			return c
		}
		// Keep the names of constants that are part of a longer string.
		if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.ADD && isString(tv.Type) && l.namesConst(b) {
			return &ir.Binary{Op: "+", X: l.expr(b.X), Y: l.expr(b.Y)}
		}
		return l.constant(tv.Value, tv.Type)
	}
	switch e := e.(type) {
	case *ast.Ident:
		return l.ident(e)
	case *ast.SelectorExpr:
		return l.selector(e)
	case *ast.CallExpr:
		return l.call(e, false)
	case *ast.BinaryExpr:
		return l.binary(e)
	case *ast.UnaryExpr:
		return l.unary(e)
	case *ast.StarExpr:
		return l.deref(l.base(e.X), l.info.TypeOf(e))
	case *ast.IndexExpr:
		return l.index(e)
	case *ast.SliceExpr:
		return l.slice(e)
	case *ast.CompositeLit:
		return l.composite(e, l.info.TypeOf(e))
	case *ast.FuncLit:
		return l.funcLit(e, false)
	case *ast.TypeAssertExpr:
		return l.typeAssert(e)
	case *ast.IndexListExpr:
		return l.genericFuncValue(e, e.X)
	}
	return l.unsupported(e, "this expression")
}

// deref returns the value that a pointer refers to.
func (l *lower) deref(x ir.Expr, elem types.Type) ir.Expr {
	if l.anyPointer(elem) {
		return &ir.Deref{X: x, Boxed: l.boxFlag(elem)}
	}
	if l.needsBox(elem) {
		return &ir.Member{X: x, Name: "v"}
	}
	return x
}

// constRef returns a reference to a named constant in the output, if e is one.
func (l *lower) constRef(e ast.Expr) ir.Expr {
	var id *ast.Ident
	switch e := e.(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	default:
		return nil
	}
	c, ok := l.info.ObjectOf(id).(*types.Const)
	if !ok || c.Pkg() == nil || c.Parent() != c.Pkg().Scope() {
		return nil
	}
	if s := l.sources[c.Pkg().Path()]; s == nil || s.std || l.src.dynamic[s.path] {
		return nil
	}
	if n := namedType(c.Type()); n != nil && n.Obj().Pkg() != nil {
		// Standard types such as time.Duration are converted when inlined, so
		// using the value lets the conversion be done now.
		if s := l.sources[n.Obj().Pkg().Path()]; s == nil || s.std {
			return nil
		}
	}
	return &ir.SymRef{Sym: l.sym(c.Pkg().Path(), c.Name(), ir.SymConst, c.Exported())}
}

// namesConst reports whether a concatenation refers to a named constant.
func (l *lower) namesConst(e ast.Expr) bool {
	e = ast.Unparen(e)
	if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.ADD {
		return l.namesConst(b.X) || l.namesConst(b.Y)
	}
	return l.constRef(e) != nil
}

func (l *lower) constant(v constant.Value, t types.Type) ir.Expr {
	if v.Kind() == constant.String {
		return &ir.StrLit{Value: constant.StringVal(v)}
	}
	if isFloat(t) || v.Kind() == constant.Complex {
		v = constant.ToFloat(v)
	} else if i := constant.ToInt(v); isInteger(t) && i.Kind() == constant.Int {
		v = i
	}
	text, ok := constText(v)
	if !ok {
		return &ir.Undefined{}
	}
	return &ir.Lit{Text: text}
}

// cond lowers a condition, where undefined can stand for false.
func (l *lower) cond(e ast.Expr) ir.Expr {
	e = ast.Unparen(e)
	if l.info.Types[e].Value == nil {
		switch e := e.(type) {
		case *ast.UnaryExpr:
			if e.Op == token.NOT {
				return &ir.Unary{Op: "!", X: l.cond(e.X)}
			}
		case *ast.BinaryExpr:
			if e.Op == token.LAND || e.Op == token.LOR {
				return &ir.Binary{Op: e.Op.String(), X: l.cond(e.X), Y: l.cond(e.Y)}
			}
		}
	}
	x := l.expr(e)
	if b, ok := x.(*ir.Binary); ok && b.Op == "??" {
		if lit, ok := b.Y.(*ir.Lit); ok && lit.Text == "false" {
			return b.X
		}
	}
	return x
}

// store lowers a value that is kept somewhere of type t, copying it if both
// places could be used to modify it. A nil t means the value's own type.
func (l *lower) store(e ast.Expr, t types.Type) ir.Expr {
	x := l.expr(e)
	from := l.info.TypeOf(e)
	if from == nil {
		return x
	}
	if typeParam(from) != nil {
		if !l.isFresh(e) && !l.keptOnce(e) {
			if facts, i := l.tparamIndex(from); facts != nil {
				l.setInt(facts.Stores, i)
			}
		}
	} else if l.copied(from) && !l.isFresh(e) && !l.movable(e) {
		x = &ir.Copy{X: x, Type: from}
		l.from(x, e)
	}
	x = l.convert(e, x, t)
	l.from(x, e)
	return x
}

// value is like store, for places that a generic function does not keep.
func (l *lower) value(e ast.Expr, t types.Type) ir.Expr {
	if typeParam(l.info.TypeOf(e)) != nil {
		return l.convert(e, l.expr(e), t)
	}
	return l.store(e, t)
}

// movable reports whether e is a struct variable that is not used again.
func (l *lower) movable(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	v, _ := l.info.ObjectOf(id).(*types.Var)
	return v != nil && l.owned[v] && !l.aliased[v] && l.vars[v].lastUse(id.Pos())
}

// isFresh reports whether a struct value was just created, so that nothing else
// refers to it.
func (l *lower) isFresh(e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.CompositeLit:
		return true
	case *ast.CallExpr:
		if l.info.Types[e.Fun].IsType() {
			return l.changesStruct(e) || l.isFresh(e.Args[0])
		}
		if fn := calledFunc(l.info, e); fn != nil {
			// A generic function does not copy the values it returns.
			if r := fn.Origin().Signature().Results(); r.Len() == 1 && typeParam(r.At(0).Type()) != nil {
				return false
			}
		}
		return true
	case *ast.UnaryExpr:
		return e.Op == token.ARROW
	}
	return false
}

// convert converts a lowered value to type t.
func (l *lower) convert(e ast.Expr, x ir.Expr, t types.Type) ir.Expr {
	if t == nil {
		return x
	}
	from := l.info.TypeOf(e)
	if _, isNil := x.(*ir.Null); isNil {
		if _, ok := core(t).(*types.Slice); ok {
			return &ir.Array{}
		}
	}
	if _, ok := t.Underlying().(*types.Signature); ok && typeParam(t) == nil {
		if l.asyncValue(e) && !l.isAsyncType(t) {
			l.errorf(e, "async function used where a sync function is expected; use a named function type with //js:async")
		}
	}
	l.checkReadonlyFunc(e, t)
	if !isInterface(t) {
		return x
	}
	l.checkAsyncMethods(e, from, t)
	return l.toIface(e, x, from, t)
}

// checkAsyncMethods reports async methods of the type from that callers of the
// interface type to would call as if they were sync.
func (l *lower) checkAsyncMethods(n ast.Node, from, to types.Type) {
	if from == nil || !isInterface(to) || typeParam(from) != nil || typeParam(to) != nil {
		return
	}
	for m := range to.Underlying().(*types.Interface).Methods() {
		if l.methodDirective(m, "async") {
			continue
		}
		obj, _, _ := types.LookupFieldOrMethod(from, true, m.Pkg(), m.Name())
		fn, ok := obj.(*types.Func)
		if !ok {
			continue
		}
		async := false
		if isInterface(fn.Signature().Recv().Type()) {
			async = l.methodDirective(fn, "async")
		} else {
			async = l.factsFor(funcKey(fn)).Async
		}
		if !async {
			continue
		}
		hint := ""
		if m.Pkg() != nil {
			if s := l.sources[m.Pkg().Path()]; s != nil && !s.std {
				hint = "; add //js:async to the interface's method"
			}
		}
		l.errorf(n, "async method %s used where %s expects a sync method%s", displayName(l.src, fn), l.typeName(to), hint)
	}
}

// checkAsyncAssign is checkAsyncMethods for an assignment of a value, or of a tuple.
func (l *lower) checkAsyncAssign(lhs []ast.Expr, from types.Type) {
	for i, e := range lhs {
		t := from
		if tuple, ok := from.(*types.Tuple); ok {
			t = tuple.At(i).Type()
		}
		if to := l.info.TypeOf(e); to != nil && !isBlank(e) {
			l.checkAsyncMethods(e, t, to)
		}
	}
}

// checkAsyncRange is checkAsyncMethods for a loop that assigns to existing variables.
func (l *lower) checkAsyncRange(s *ast.RangeStmt) {
	var key, value types.Type
	t := core(l.info.TypeOf(s.X))
	if p, ok := t.(*types.Pointer); ok {
		t = core(p.Elem())
	}
	switch t := t.(type) {
	case *types.Slice:
		value = t.Elem()
	case *types.Array:
		value = t.Elem()
	case *types.Map:
		key, value = t.Key(), t.Elem()
	case *types.Chan:
		key = t.Elem()
	case *types.Signature:
		if yield, ok := core(t.Params().At(0).Type()).(*types.Signature); ok {
			if yield.Params().Len() > 0 {
				key = yield.Params().At(0).Type()
			}
			if yield.Params().Len() > 1 {
				value = yield.Params().At(1).Type()
			}
		}
	}
	if s.Key != nil && key != nil {
		l.checkAsyncAssign([]ast.Expr{s.Key}, key)
	}
	if s.Value != nil && value != nil {
		l.checkAsyncAssign([]ast.Expr{s.Value}, value)
	}
}

func (l *lower) toIface(n ast.Node, x ir.Expr, from, to types.Type) ir.Expr {
	if !isInterface(to) || from == nil || isInterface(from) {
		return x
	}
	if b, ok := from.(*types.Basic); ok && b.Kind() == types.UntypedNil {
		return &ir.Null{}
	}
	l.checkReadonlyMethods(n, from, to)
	l.checkContext(n, from, to)
	if typeParam(from) != nil {
		if facts, i := l.tparamIndex(from); facts != nil {
			l.setInt(facts.Boxes, i)
		}
		return x
	}
	elem, isPtr := deref(from)
	if isPtr && typeParam(elem) != nil {
		if facts, i := l.tparamIndex(elem); facts != nil {
			l.setInt(facts.Boxes, i)
		}
		return x
	}
	if l.structType(elem) != nil {
		if namedType(elem) == nil {
			return x
		}
		ti := l.typeInfo(elem)
		if ti.Typed && ti.PtrForm != isPtr {
			have, want := "*"+l.typeName(elem), l.typeName(elem)
			if !isPtr {
				have, want = want, have
			}
			l.errorf(n, "%s cannot be stored in an interface, because type checks use %s", have, want)
		}
		l.checkForwarders(n, elem)
		return &ir.ToIface{X: x, Type: ti}
	}
	if isPtr && l.wraps(elem) && namedType(elem).NumMethods() > 0 {
		l.unsupported(n, "storing a pointer to "+l.typeName(elem)+", which is not a struct, in an interface")
	}
	if !isPtr && l.wraps(from) {
		l.checkForwarders(n, from)
		return &ir.ToIface{X: x, Type: l.typeInfo(from)}
	}
	return x
}

// checkForwarders reports methods that cannot be called through an interface,
// because they need hidden arguments that the caller would not know.
func (l *lower) checkForwarders(n ast.Node, t types.Type) {
	named := namedType(l.stdType(t))
	if named == nil || named.TypeArgs().Len() == 0 {
		return
	}
	for m := range named.Origin().Methods() {
		if m.Signature().TypeParams().Len() == 0 && len(l.factsFor(funcKey(m)).Hidden) > 0 {
			l.errorf(n, "storing %s in an interface is not supported yet, because its method %s depends on a type argument", l.typeName(t), m.Name())
			return
		}
	}
}

// asyncValue reports whether e is a function known to be async.
func (l *lower) asyncValue(e ast.Expr) bool {
	e = ast.Unparen(e)
	if t := l.info.TypeOf(e); t != nil && l.isAsyncType(t) {
		return true
	}
	switch e := e.(type) {
	case *ast.FuncLit:
		return l.factsFor(l.src.path + ".lit$" + itoa(int(e.Pos()))).Async
	case *ast.Ident:
		switch obj := l.info.ObjectOf(e).(type) {
		case *types.Var:
			return l.tasks[obj] || l.funcVars[obj] != nil && l.funcVars[obj].Async
		case *types.Func:
			return l.factsFor(funcKey(obj)).Async
		}
	case *ast.SelectorExpr:
		if fn, ok := l.info.ObjectOf(e.Sel).(*types.Func); ok {
			if sel := l.info.Selections[e]; sel != nil && isInterface(sel.Recv()) {
				return l.methodDirective(fn, "async")
			}
			return l.factsFor(funcKey(fn)).Async
		}
	}
	return false
}

// isAsyncType reports whether t is a named function type marked //js:async.
func (l *lower) isAsyncType(t types.Type) bool {
	n := namedType(t)
	return n != nil && n.Obj().Pkg() != nil && l.hasDirective(n.Obj().Pkg().Path()+"."+n.Obj().Name(), "async")
}

func (l *lower) ident(id *ast.Ident) ir.Expr {
	switch obj := l.info.ObjectOf(id).(type) {
	case *types.Var:
		return l.varRef(obj)
	case *types.Func:
		if in, ok := l.info.Instances[id]; ok {
			return l.funcValue(id, obj, in.TypeArgs)
		}
		return l.funcValue(id, obj, nil)
	}
	return l.unsupported(id, id.Name)
}

// funcValue lowers a reference to a function that is not called.
func (l *lower) funcValue(n ast.Node, fn *types.Func, targs *types.TypeList) ir.Expr {
	if !l.checkStd(n, fn) {
		return &ir.Undefined{}
	}
	if l.contextKeyParam(fn) >= 0 {
		return l.unsupported(n, "using "+displayName(l.src, fn)+" without calling it")
	}
	facts := l.factsFor(funcKey(fn))
	for i := range targs.Len() {
		if l.copied(targs.At(i)) {
			return l.unsupported(n, "using a generic function of a struct as a value")
		}
	}
	if len(facts.Hidden) == 0 && facts.Inline == nil {
		return l.funcRef(fn)
	}
	return l.wrapFunc(fn.Signature(), func(args []ir.Expr) ir.Expr {
		return l.staticCall(n, fn, args, typeArgs(targs), ir.Layout{})
	})
}

// funcRef refers to a function without calling it.
func (l *lower) funcRef(fn *types.Func) ir.Expr {
	if l.hasDirective(funcKey(fn), "polyfill") {
		return &ir.Polyfill{Name: fn.Name()}
	}
	return &ir.SymRef{Sym: l.funcSym(fn)}
}

// wrapFunc returns an arrow function with the given signature that evaluates
// call with its parameters.
func (l *lower) wrapFunc(sig *types.Signature, call func(args []ir.Expr) ir.Expr) *ir.Func {
	f := &ir.Func{OneLine: true, Rest: sig.Variadic()}
	var args []ir.Expr
	for i := range sig.Params().Len() {
		name := sig.Params().At(i).Name()
		if name == "" || name == "_" {
			name = "a" + itoa(i)
		}
		p := &ir.Local{Name: name}
		f.Params = append(f.Params, p)
		var arg ir.Expr = &ir.LocalRef{Local: p}
		if sig.Variadic() && i == sig.Params().Len()-1 {
			arg = &ir.Spread{X: arg}
		}
		args = append(args, arg)
	}
	outer, out := l.noAwait, l.out
	l.noAwait, l.out = true, nil
	x := call(args)
	extra := l.out
	l.noAwait, l.out = outer, out
	if x != nil {
		extra = append(extra, &ir.Return{X: x})
	}
	f.Body = extra
	return f
}

func (l *lower) genericFuncValue(e ast.Expr, x ast.Expr) ir.Expr {
	var id *ast.Ident
	switch x := ast.Unparen(x).(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		if l.info.Selections[x] != nil {
			return l.selector(x)
		}
		id = x.Sel
	}
	if fn, ok := l.info.ObjectOf(id).(*types.Func); ok && id != nil {
		return l.funcValue(e, fn, l.info.Instances[id].TypeArgs)
	}
	return l.unsupported(e, "this expression")
}

// path follows embedded fields, returning the last one's value and type.
func (l *lower) path(x ir.Expr, t types.Type, index []int) (ir.Expr, types.Type) {
	for _, i := range index {
		elem := t
		if p, ok := t.Underlying().(*types.Pointer); ok {
			elem = p.Elem()
		}
		f := elem.Underlying().(*types.Struct).Field(i)
		x, t = l.member(x, f.Name()), f.Type()
	}
	return x, t
}

// member selects a field. Selecting from a copy does not need the copy.
func (l *lower) member(x ir.Expr, name string) ir.Expr {
	if c, ok := x.(*ir.Copy); ok {
		x = c.X
	}
	return &ir.Member{X: x, Name: name}
}

// base lowers the left side of a selector. Selecting from a missing or nil
// pointer throws, so a map access needs no fallback.
func (l *lower) base(e ast.Expr) ir.Expr {
	if ix, m := l.mapIndex(e); ix != nil {
		if _, isPtr := deref(m.Elem()); isPtr {
			return &ir.Call{Fun: &ir.Member{X: l.expr(ix.X), Name: "get"}, Args: []ir.Expr{l.value(ix.Index, m.Key())}}
		}
	}
	return l.expr(e)
}

func (l *lower) selector(e *ast.SelectorExpr) ir.Expr {
	sel := l.info.Selections[e]
	if sel == nil {
		switch obj := l.info.ObjectOf(e.Sel).(type) {
		case *types.Var:
			if s := l.sources[obj.Pkg().Path()]; s == nil || s.std && s.types.Scope().Lookup(obj.Name()) == nil {
				l.errorf(e, "%s.%s is not supported by esgo%s", obj.Pkg().Name(), obj.Name(), instead(obj.Pkg()))
				return &ir.Undefined{}
			}
			return &ir.SymRef{Sym: l.varSym(obj)}
		case *types.Func:
			return l.funcValue(e, obj, l.info.Instances[e.Sel].TypeArgs)
		}
		return l.unsupported(e, "this selector")
	}
	if fn, ok := sel.Obj().(*types.Func); ok && l.contextKeyParam(fn) >= 0 {
		return l.unsupported(e, "using "+displayName(l.src, fn)+" without calling it")
	}
	// A generic method has its type arguments here.
	sig, _ := sel.Type().(*types.Signature)
	inst := l.info.Instances[e.Sel]
	targs := typeArgs(inst.TypeArgs)
	if inst.Type != nil {
		sig = inst.Type.(*types.Signature)
		if sel.Kind() == types.MethodExpr {
			params := append([]*types.Var{types.NewParam(token.NoPos, nil, "", sel.Recv())}, slices.Collect(sig.Params().Variables())...)
			sig = types.NewSignatureType(nil, nil, nil, types.NewTuple(params...), sig.Results(), sig.Variadic())
		}
	}
	switch sel.Kind() {
	case types.FieldVal:
		x, _ := l.path(l.base(e.X), sel.Recv(), sel.Index())
		return x
	case types.MethodVal:
		fn := sel.Obj().(*types.Func)
		if !isInterface(sel.Recv()) && !l.checkStd(e, fn) {
			return &ir.Undefined{}
		}
		if l.stable(e.X) || l.isJSValue(l.info.TypeOf(e.X)) {
			return l.wrapFunc(sig, func(args []ir.Expr) ir.Expr {
				return l.methodCall(e, l.recvExpr(e, sel, fn), sel, fn, targs, args, ir.Layout{})
			})
		}
		// The receiver is evaluated now: ((x) => (args) => T_M(x, args))(recv)
		recv := l.recvExpr(e, sel, fn)
		if t := l.info.TypeOf(e.X); l.copied(t) {
			if _, ptrRecv := deref(fn.Signature().Recv().Type()); !ptrRecv && !l.isFresh(e.X) {
				recv = &ir.Copy{X: recv, Type: t}
			}
		}
		x := &ir.Local{Name: "x"}
		f := l.wrapFunc(sig, func(args []ir.Expr) ir.Expr {
			return l.methodCall(e, &ir.LocalRef{Local: x}, sel, fn, targs, args, ir.Layout{})
		})
		return &ir.Call{Fun: &ir.Func{Params: []*ir.Local{x}, Body: []ir.Stmt{&ir.Return{X: f}}, OneLine: true}, Args: []ir.Expr{recv}}
	case types.MethodExpr:
		fn := sel.Obj().(*types.Func)
		if len(sel.Index()) == 1 && !isInterface(sel.Recv()) && typeParam(sel.Recv()) == nil {
			facts := l.factsFor(funcKey(fn))
			elem, isPtr := deref(sel.Recv())
			_, ptrRecv := deref(fn.Signature().Recv().Type())
			sameRecv := isPtr == ptrRecv || !l.needsBox(elem)
			if sameRecv && len(facts.Hidden) == 0 && facts.Inline == nil && l.checkStd(e, fn) {
				return &ir.SymRef{Sym: l.funcSym(fn)}
			}
		}
		return l.wrapFunc(sig, func(args []ir.Expr) ir.Expr {
			return l.methodCall(e, args[0], sel, fn, targs, args[1:], ir.Layout{})
		})
	}
	return l.unsupported(e, "this method expression")
}

// checkStd reports standard library functions that esgo does not implement.
func (l *lower) checkStd(n ast.Node, fn *types.Func) bool {
	fn = fn.Origin()
	if fn.Pkg() == nil {
		return true
	}
	s := l.sources[fn.Pkg().Path()]
	if s != nil && !s.std {
		return true
	}
	if recv := fn.Signature().Recv(); recv != nil && isInterface(recv.Type()) && (s == nil || recvNamed(fn) == nil) {
		return true // it can only have types that are supported
	}
	if s != nil {
		if recv := recvNamed(fn); recv != nil {
			if t, ok := s.types.Scope().Lookup(recv.Obj().Name()).(*types.TypeName); ok {
				obj, _, _ := types.LookupFieldOrMethod(t.Type(), true, s.types, fn.Name())
				if _, ok := obj.(*types.Func); ok {
					return true
				}
			}
		} else if _, ok := s.types.Scope().Lookup(fn.Name()).(*types.Func); ok {
			return true
		}
	}
	l.errorf(n, "%s is not supported by esgo%s", displayName(l.src, fn), instead(fn.Pkg()))
	return false
}

// instead returns the end of an error about a standard library package, which
// tells what to use if there is a replacement.
func instead(pkg *types.Package) string {
	if pkg.Path() == "net/url" {
		return "; use pkg.termer.net/esgo/weburl"
	}
	return ""
}

func (l *lower) binary(e *ast.BinaryExpr) ir.Expr {
	t := l.info.TypeOf(e.X)
	switch e.Op {
	case token.LAND, token.LOR:
		return &ir.Binary{Op: e.Op.String(), X: l.expr(e.X), Y: l.expr(e.Y)}
	case token.EQL, token.NEQ:
		xNil, yNil := l.info.Types[e.X].IsNil(), l.info.Types[e.Y].IsNil()
		var x ir.Expr
		if xNil {
			x = l.equal(l.expr(e.Y), l.info.TypeOf(e.Y), &ir.Null{}, nil, true, e)
		} else {
			x = l.equal(l.expr(e.X), t, l.expr(e.Y), l.info.TypeOf(e.Y), yNil, e)
		}
		if e.Op == token.EQL {
			return x
		}
		if b, ok := x.(*ir.Binary); ok && b.Op == "===" {
			return &ir.Binary{Op: "!==", X: b.X, Y: b.Y}
		} else if ok && b.Op == "==" {
			return &ir.Binary{Op: "!=", X: b.X, Y: b.Y}
		}
		return &ir.Unary{Op: "!", X: x}
	case token.LSS, token.LEQ, token.GTR, token.GEQ:
		return &ir.Binary{Op: e.Op.String(), X: l.expr(e.X), Y: l.expr(e.Y)}
	}
	op := e.Op.String()
	if op == "<<" || op == ">>" {
		return l.bitOp(op, l.operand(op, e.X), l.operand(op, e.Y), l.info.TypeOf(e), l.shiftCount(e.Y), e)
	}
	return l.arith(op, l.operand(op, e.X), l.operand(op, e.Y), l.info.TypeOf(e), e)
}

// arith lowers an arithmetic operation with a result of type t.
func (l *lower) arith(op string, x, y ir.Expr, t types.Type, n ast.Node) ir.Expr {
	if bitwise[op] {
		return l.bitOp(op, x, y, t, -1, n)
	}
	if b, ok := t.Underlying().(*types.Basic); ok && b.Info()&types.IsComplex != 0 {
		return l.unsupported(n, "complex numbers")
	}
	if tp := typeParam(t); tp != nil && op != "+" && op != "-" && op != "*" {
		ints, floats := typeSet(tp)
		if ints && floats {
			return l.unsupported(n, "dividing a type that could be an integer or a float")
		}
		if ints {
			t = types.Typ[types.Int]
		}
	}
	switch {
	case isInteger(t) && op != "%":
		k, _ := intKindOf(t)
		return l.intArith(op, x, y, k)
	case op == "%":
		return &ir.IntRem{X: x, Y: y}
	}
	return &ir.Binary{Op: op, X: x, Y: y}
}

// typeSet reports whether a type parameter allows integers and floats.
func typeSet(tp *types.TypeParam) (ints, floats bool) {
	var visit func(t types.Type)
	visit = func(t types.Type) {
		switch u := t.Underlying().(type) {
		case *types.Interface:
			for e := range u.EmbeddedTypes() {
				visit(e)
			}
		case *types.Union:
			for term := range u.Terms() {
				visit(term.Type())
			}
		case *types.Basic:
			ints = ints || isInteger(u)
			floats = floats || isFloat(u)
		}
	}
	visit(tp.Constraint())
	return
}

// equal lowers x == y.
func (l *lower) equal(x ir.Expr, tx types.Type, y ir.Expr, ty types.Type, isNil bool, n ast.Node) ir.Expr {
	if isNil {
		if _, ok := core(tx).(*types.Slice); ok {
			name := "s"
			if b, ok := n.(*ast.BinaryExpr); ok {
				if id, ok := ast.Unparen(b.X).(*ast.Ident); ok {
					name = id.Name
				}
			}
			l.errorf(n, "cannot compare slice to nil; use len(%s) == 0", name)
			return &ir.Undefined{}
		}
		if b, ok := x.(*ir.Binary); ok && b.Op == "??" {
			if _, ok := b.Y.(*ir.Null); ok {
				x = b.X
			}
		}
		return &ir.Binary{Op: "==", X: x, Y: &ir.Null{}}
	}
	if tp := typeParam(tx); tp != nil {
		if facts, i := l.tparamIndex(tx); facts != nil {
			l.setInt(facts.Compares, i)
		}
		return &ir.Binary{Op: "===", X: x, Y: y}
	}
	ix, iy := isInterface(tx), isInterface(ty)
	if ix && iy {
		return &ir.Call{Fun: &ir.Polyfill{Name: "equal"}, Args: []ir.Expr{x, y}}
	}
	if ix || iy {
		if ix {
			y = l.toIface(n, y, ty, tx)
		} else {
			x = l.toIface(n, x, tx, ty)
		}
		_, wx := x.(*ir.ToIface)
		_, wy := y.(*ir.ToIface)
		elemX, ptrX := deref(tx)
		elemY, ptrY := deref(ty)
		if wx && !ptrX && l.structType(elemX) != nil || wy && !ptrY && l.structType(elemY) != nil {
			return l.unsupported(n, "comparing a struct with an interface")
		}
		if wx && !ptrX || wy && !ptrY {
			return &ir.Call{Fun: &ir.Polyfill{Name: "equal"}, Args: []ir.Expr{x, y}}
		}
		return &ir.Binary{Op: "===", X: x, Y: y}
	}
	if _, ok := tx.Underlying().(*types.Array); ok {
		return l.unsupported(n, "comparing arrays")
	}
	if l.structType(tx) != nil {
		ti := l.typeInfo(tx)
		if ti.Sym == nil {
			return l.unsupported(n, "comparing unnamed structs")
		}
		l.checkComparable(l.structType(tx), n)
		return &ir.Equal{X: x, Y: y, Type: ti, Of: tx}
	}
	return &ir.Binary{Op: "===", X: x, Y: y}
}

func (l *lower) checkComparable(s *types.Struct, n ast.Node) {
	for f := range s.Fields() {
		if _, ok := f.Type().Underlying().(*types.Array); ok {
			l.unsupported(n, "comparing arrays")
		}
		if l.structType(f.Type()) != nil && l.typeInfo(f.Type()).Sym == nil {
			l.unsupported(n, "comparing unnamed structs")
		} else if s := l.structType(f.Type()); s != nil {
			l.checkComparable(s, n)
		}
	}
}

func (l *lower) unary(e *ast.UnaryExpr) ir.Expr {
	switch e.Op {
	case token.NOT:
		return &ir.Unary{Op: "!", X: l.expr(e.X)}
	case token.SUB:
		x := &ir.Unary{Op: "-", X: l.operand("-", e.X)}
		if k, ok := intKindOf(l.info.TypeOf(e)); ok && typeParam(l.info.TypeOf(e)) == nil && !k.rune {
			return k.wrap(x)
		}
		return x
	case token.ADD:
		return l.expr(e.X)
	case token.XOR:
		return l.complement(e)
	case token.ARROW:
		l.markAsync(e, "channel receive")
		return &ir.Index{X: &ir.Await{X: &ir.Call{Fun: &ir.Member{X: l.expr(e.X), Name: "recv"}}}, I: &ir.Lit{Text: "0"}}
	case token.AND:
		if pkg := l.foreignVar(e.X); pkg != "" {
			l.errorf(e, "cannot take address of variable of package %s", pkg)
		}
		return l.address(e.X)
	}
	return l.unsupported(e, "this operator")
}

// address lowers &e.
func (l *lower) address(e ast.Expr) ir.Expr {
	e = ast.Unparen(e)
	t := l.info.TypeOf(e)
	if !l.needsBox(t) {
		return l.expr(e)
	}
	if lit, ok := e.(*ast.CompositeLit); ok {
		return l.toPtr(l.expr(lit), t)
	}
	switch e := e.(type) {
	case *ast.Ident:
		v := l.info.ObjectOf(e).(*types.Var)
		switch x := l.varRef(v).(type) {
		case *ir.Member:
			if x.Name == "v" {
				return x.X
			}
		case *ir.Deref:
			return x.X
		}
		return l.fieldPtr(l.varRef(v), t)
	case *ast.StarExpr:
		return l.expr(e.X)
	case *ast.SelectorExpr:
		if l.info.Selections[e] == nil || l.stableObject(e.X) {
			return l.fieldPtr(l.expr(e), t)
		}
		// The struct is found now: ((x) => ({ get v() { return x.N } }))(p.next)
		if m, ok := l.expr(e).(*ir.Member); ok {
			x := &ir.Local{Name: "x"}
			return &ir.Call{
				Fun:  &ir.Func{Params: []*ir.Local{x}, OneLine: true, Body: []ir.Stmt{&ir.Return{X: l.fieldPtr(&ir.Member{X: &ir.LocalRef{Local: x}, Name: m.Name}, t)}}},
				Args: []ir.Expr{m.X},
			}
		}
	case *ast.IndexExpr:
		if l.stableObject(e.X) && l.stable(e.Index) {
			return l.fieldPtr(l.expr(e), t)
		}
		if m, ok := l.expr(e).(*ir.Index); ok {
			s, i := &ir.Local{Name: "s"}, &ir.Local{Name: "i"}
			return &ir.Call{
				Fun: &ir.Func{Params: []*ir.Local{s, i}, OneLine: true, Body: []ir.Stmt{&ir.Return{
					X: l.fieldPtr(&ir.Index{X: &ir.LocalRef{Local: s}, I: &ir.LocalRef{Local: i}, Checked: true}, t),
				}}},
				Args: []ir.Expr{m.X, m.I},
			}
		}
	}
	return l.unsupported(e, "a pointer to part of a value that could change; put the value in a variable")
}

// stableObject reports whether e always refers to the same object, even if the
// object's contents change.
func (l *lower) stableObject(e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		v, ok := l.info.ObjectOf(e).(*types.Var)
		if !ok {
			return false
		}
		vi := l.vars[v]
		return vi == nil || vi.assigns == 0 && !l.selfAppended(v) || vi.addrTaken && !l.needsBox(v.Type())
	case *ast.SelectorExpr:
		// A nested struct is replaced in place, not reassigned.
		sel := l.info.Selections[e]
		return sel != nil && sel.Kind() == types.FieldVal && l.structType(l.info.TypeOf(e)) != nil && l.stableObject(e.X)
	}
	return false
}

func (l *lower) isNotNull(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	v, _ := l.info.ObjectOf(id).(*types.Var)
	return v != nil && l.notNull[v]
}

// mapGet lowers a map access.
func (l *lower) mapGet(ix *ast.IndexExpr, m *types.Map) ir.Expr {
	get := &ir.Call{
		Fun:  &ir.Member{X: l.expr(ix.X), Name: "get", Optional: !l.isNotNull(ix.X)},
		Args: []ir.Expr{l.value(ix.Index, m.Key())}, MapGet: true,
	}
	zero := l.zero(m.Elem(), ix)
	if _, ok := zero.(*ir.Undefined); ok {
		return get
	}
	return &ir.Binary{Op: "??", X: get, Y: zero}
}

func (l *lower) index(e *ast.IndexExpr) ir.Expr {
	if tv := l.info.Types[e.X]; tv.IsType() || tv.Type == nil {
		return l.genericFuncValue(e, e.X)
	}
	t := l.info.TypeOf(e.X)
	if _, ok := t.Underlying().(*types.Signature); ok {
		return l.genericFuncValue(e, e.X)
	}
	if ix, m := l.mapIndex(e); ix != nil {
		return l.mapGet(ix, m)
	}
	if id, ok := ast.Unparen(e.X).(*ast.Ident); ok {
		// Functions in a js.FuncOf callback can use its arguments too.
		for ctx := l.fn; ctx != nil; ctx = ctx.parent {
			if ctx.jsArgs == nil || l.info.ObjectOf(id) != ctx.jsArgs.args {
				continue
			}
			if n, ok := constant.Int64Val(constant.ToInt(valueOr(l.info.Types[e.Index].Value))); ok && int(n) < len(ctx.jsArgs.params) {
				return &ir.LocalRef{Local: ctx.jsArgs.params[n]}
			}
		}
	}
	if isString(t) {
		x := l.expr(e.X)
		return &ir.Call{Fun: &ir.Member{X: x, Name: "charCodeAt"}, Args: []ir.Expr{&ir.Bounded{I: l.expr(e.Index), X: x}}}
	}
	if _, ok := core(t).(*types.Interface); ok {
		return l.unsupported(e, "indexing a type parameter")
	}
	return &ir.Index{X: l.expr(e.X), I: l.narrowByte(e.Index, l.expr(e.Index)), Checked: true}
}

func valueOr(v constant.Value) constant.Value {
	if v == nil {
		return constant.MakeUnknown()
	}
	return v
}

func (l *lower) slice(e *ast.SliceExpr) ir.Expr {
	t := l.info.TypeOf(e.X)
	u := core(t)
	if p, ok := u.(*types.Pointer); ok {
		u = p.Elem().Underlying()
	}
	if _, ok := u.(*types.Array); ok {
		if p, isPtr := deref(t); isPtr {
			t = p
		}
	}
	if inner, ok := ast.Unparen(e.X).(*ast.SliceExpr); ok && inner.High == nil && inner.Low != nil && e.Low == nil && e.High != nil && l.repeatable(inner.Low) {
		// x[a:][:n] copies only what is needed.
		if _, isSlice := u.(*types.Slice); isSlice {
			low := l.expr(inner.Low)
			return &ir.Call{Fun: &ir.Member{X: l.expr(inner.X), Name: "slice"}, Args: []ir.Expr{low, &ir.Binary{Op: "+", X: l.expr(inner.Low), Y: l.expr(e.High)}}}
		}
	}
	// A capacity limits what appending can overwrite, and slices are copies here.
	x := l.expr(e.X)
	if isString(t) && e.Low == nil && e.High == nil {
		return x
	}
	var args []ir.Expr
	if e.Low != nil {
		args = append(args, l.expr(e.Low))
	} else if e.High != nil {
		args = append(args, &ir.Lit{Text: "0"})
	}
	if e.High != nil {
		args = append(args, l.expr(e.High))
	}
	return &ir.Call{Fun: &ir.Member{X: x, Name: "slice"}, Args: args}
}

// layout records the line breaks in a list between two delimiters.
func (l *lower) layout(open token.Pos, items []ast.Expr, end token.Pos) ir.Layout {
	var out ir.Layout
	prev := open
	for _, item := range items {
		out.NL = append(out.NL, l.line(item.Pos()) > l.line(prev))
		prev = item.End()
	}
	out.Close = len(items) > 0 && l.line(end) > l.line(prev)
	return out
}

// composite lowers a composite literal of type t.
func (l *lower) composite(e *ast.CompositeLit, t types.Type) ir.Expr {
	layout := l.layout(e.Lbrace, e.Elts, e.Rbrace)
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem() // an elided &T
	}
	elem := func(x ast.Expr, t types.Type) ir.Expr {
		if lit, ok := x.(*ast.CompositeLit); ok && lit.Type == nil {
			return l.composite(lit, t)
		}
		return l.store(x, t)
	}
	switch u := t.Underlying().(type) {
	case *types.Struct:
		return l.structLit(e, t, u, layout, elem)
	case *types.Slice, *types.Array:
		et := u.(interface{ Elem() types.Type }).Elem()
		out := &ir.Array{Layout: layout}
		var at []int // the index of each element
		size, ordered := 0, true
		for i, x := range e.Elts {
			index := size
			if i > 0 {
				index = at[i-1] + 1
			}
			if kv, ok := x.(*ast.KeyValueExpr); ok {
				n, _ := constant.Int64Val(constant.ToInt(l.info.Types[kv.Key].Value))
				index, x = int(n), kv.Value
			}
			ordered = ordered && index == i
			at = append(at, index)
			size = max(size, index+1)
			out.Elems = append(out.Elems, l.storedByte(x, elem(x, et), et))
		}
		if a, ok := u.(*types.Array); ok {
			size = int(a.Len())
		}
		if ordered && size == len(out.Elems) {
			return out
		}
		if size <= 16 {
			elems := make([]ir.Expr, size)
			for i, x := range out.Elems {
				elems[at[i]] = x
			}
			for i := range elems {
				if elems[i] == nil {
					elems[i] = l.zero(et, e)
				}
			}
			if !ordered && slices.ContainsFunc(out.Elems, func(x ir.Expr) bool { return !isPure(x) }) {
				return l.unsupported(e, "a literal that calls functions for elements out of order")
			}
			return &ir.Array{Elems: elems}
		}
		items := &ir.Object{}
		for i, x := range out.Elems {
			items.Props = append(items.Props, ir.Prop{Name: itoa(at[i]), Value: x})
		}
		return &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Object"}, Name: "assign"}, Args: []ir.Expr{l.filled(intLit(size), et, e), items}}
	case *types.Map:
		entries := &ir.Array{Layout: layout}
		for _, x := range e.Elts {
			kv := x.(*ast.KeyValueExpr)
			entries.Elems = append(entries.Elems, &ir.Array{Elems: []ir.Expr{elem(kv.Key, u.Key()), elem(kv.Value, u.Elem())}})
		}
		m := &ir.NewExpr{Fun: &ir.Global{Name: "Map"}}
		if len(entries.Elems) > 0 {
			m.Args = []ir.Expr{entries}
		}
		return m
	}
	return l.unsupported(e, "this literal")
}

func (l *lower) structLit(e *ast.CompositeLit, t types.Type, s *types.Struct, layout ir.Layout, elem func(ast.Expr, types.Type) ir.Expr) ir.Expr {
	if l.isStdWithoutVersion(t) {
		l.errorf(e, "type %s is not supported by esgo%s", l.typeName(t), instead(namedType(t).Obj().Pkg()))
		return &ir.Undefined{}
	}
	if l.isJSValue(t) {
		return l.zero(t, e) // its fields are not exported
	}
	if l.stdType(t) != t {
		// esgo's version has other fields, or is not a struct.
		if s = l.structType(t); s == nil {
			return l.zero(t, e)
		}
	}
	ti := l.typeInfo(t)
	c := &ir.Construct{Type: ti, Fields: make([]ir.Expr, s.NumFields())}
	last, impure := -1, 0
	ordered := true
	all := true
	for i, x := range e.Elts {
		at := i
		if kv, ok := x.(*ast.KeyValueExpr); ok {
			x = kv.Value
			name := kv.Key.(*ast.Ident).Name
			found := false
			for j := range s.NumFields() {
				if s.Field(j).Name() == name {
					at = j
					found = true
				}
			}
			if !found {
				return l.unsupported(e, "setting the field of an embedded struct in a literal")
			}
		}
		c.Fields[at] = elem(x, s.Field(at).Type())
		if !isPure(c.Fields[at]) {
			impure++
		}
		if at < last {
			ordered = false
		}
		last = at
	}
	if !ordered && impure > 1 {
		l.unsupported(e, "a struct literal that calls functions for fields out of order; put the values in variables")
	}
	for i := range c.Fields {
		if c.Fields[i] == nil {
			all = false
			c.Fields[i] = l.zero(s.Field(i).Type(), e)
		}
	}
	if all && ordered {
		c.Layout = layout
	} else if layout.Close {
		// Keep one field per line if the source had that.
		c.Layout = ir.Layout{NL: make([]bool, len(c.Fields)), Close: true}
		for i := range c.Layout.NL {
			c.Layout.NL[i] = true
		}
	}
	return c
}

// isStdWithoutVersion reports whether t is a standard library struct that esgo
// does not implement.
func (l *lower) isStdWithoutVersion(t types.Type) bool {
	n := namedType(t)
	if n == nil || n.Obj().Pkg() == nil || l.isJSValue(t) {
		return false
	}
	s := l.sources[n.Obj().Pkg().Path()]
	if s == nil {
		return n.Obj().Pkg().Path() != metaPath
	}
	return s.std && s.types.Scope().Lookup(n.Obj().Name()) == nil
}

// tupleValue lowers an expression with several results, including comma-ok forms,
// to an array.
func (l *lower) tupleValue(e ast.Expr) ir.Expr {
	e = ast.Unparen(e)
	switch e := e.(type) {
	case *ast.IndexExpr:
		if ix, m := l.mapIndex(e); ix != nil {
			if !l.repeatable(ix.X) || !l.repeatable(ix.Index) {
				return l.unsupported(e, "this comma-ok map access")
			}
			key := l.value(ix.Index, m.Key())
			has := &ir.Call{Fun: &ir.Member{X: l.expr(ix.X), Name: "has", Optional: true}, Args: []ir.Expr{key}}
			return &ir.Array{Elems: []ir.Expr{l.mapGet(ix, m), &ir.Binary{Op: "??", X: has, Y: &ir.Lit{Text: "false"}}}}
		}
	case *ast.TypeAssertExpr:
		x, t := l.expr(e.X), l.info.TypeOf(e.Type)
		if !repeats(x) && !isConstant(x) {
			return l.unsupported(e, "this comma-ok type assertion")
		}
		has := l.typeTest(x, t, e.Type)
		return &ir.Array{Elems: []ir.Expr{&ir.Cond{Test: has, A: l.unwrap(x, t), B: l.zero(t, e)}, has}}
	case *ast.UnaryExpr:
		return l.unsupported(e, "this channel receive")
	}
	return l.expr(e)
}

// zeroTime is the start of the year 1, which is Go's zero time.Time, in
// milliseconds since 1970. Package time has the same number.
const zeroTime = "-621355968e5"

func isTime(t types.Type) bool {
	n := namedType(t)
	return n != nil && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "time" && n.Obj().Name() == "Time"
}

// zero returns the zero value of t.
func (l *lower) zero(t types.Type, n ast.Node) ir.Expr {
	if tp := typeParam(t); tp != nil {
		return &ir.Call{Fun: l.hiddenLocal(tp, "zero", "")}
	}
	if l.isJSValue(t) {
		return &ir.Undefined{}
	}
	if isPromise(t) {
		return &ir.Null{}
	}
	switch u := l.stdType(t).Underlying().(type) {
	case *types.Basic:
		switch {
		case isTime(t):
			return &ir.Lit{Text: zeroTime}
		case u.Info()&types.IsString != 0:
			return &ir.StrLit{}
		case u.Info()&types.IsBoolean != 0:
			return &ir.Lit{Text: "false"}
		case u.Info()&types.IsNumeric != 0:
			return &ir.Lit{Text: "0"}
		}
		return &ir.Null{}
	case *types.Slice:
		return &ir.Array{}
	case *types.Struct:
		if l.isStdWithoutVersion(t) {
			l.errorf(n, "type %s is not supported by esgo%s", l.typeName(t), instead(namedType(t).Obj().Pkg()))
			return &ir.Undefined{}
		}
		c := &ir.Construct{Type: l.typeInfo(t)}
		for f := range u.Fields() {
			c.Fields = append(c.Fields, l.zero(f.Type(), n))
		}
		return c
	case *types.Array:
		if u.Len() <= 16 {
			a := &ir.Array{}
			for range u.Len() {
				a.Elems = append(a.Elems, l.zero(u.Elem(), n))
			}
			return a
		}
		return l.filled(&ir.Lit{Text: strconv.FormatInt(u.Len(), 10)}, u.Elem(), n)
	}
	return &ir.Null{}
}

// filled returns an array with n zero values.
func (l *lower) filled(n ir.Expr, elem types.Type, at ast.Node) ir.Expr {
	zero := l.zero(elem, at)
	switch zero.(type) {
	case *ir.Lit, *ir.StrLit, *ir.Null:
		return &ir.Call{Fun: &ir.Member{X: &ir.NewExpr{Fun: &ir.Global{Name: "Array"}, Args: []ir.Expr{n}}, Name: "fill"}, Args: []ir.Expr{zero}}
	}
	return &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Array"}, Name: "from"}, Args: []ir.Expr{
		&ir.Object{Props: []ir.Prop{{Name: "length", Value: n}}}, &ir.Func{Body: []ir.Stmt{&ir.Return{X: zero}}, OneLine: true},
	}}
}

func (l *lower) zeroFunc(t types.Type, n ast.Node) ir.Expr {
	if tp := typeParam(t); tp != nil {
		return l.hiddenLocal(tp, "zero", "")
	}
	return &ir.Func{Body: []ir.Stmt{&ir.Return{X: l.zero(t, n)}}, OneLine: true}
}

func (l *lower) typeAssert(e *ast.TypeAssertExpr) ir.Expr {
	x := l.expr(e.X)
	t := l.info.TypeOf(e.Type)
	if !isSimpleRef(x) {
		// The value is needed twice in development, so only a variable can be
		// checked. The type itself is always validated.
		l.typeTest(&ir.Null{}, t, e.Type)
		return l.unwrap(x, t)
	}
	return &ir.TypeAssert{X: l.unwrap(x, t), Test: l.typeTest(x, t, e.Type), Name: l.typeName(t)}
}

// unwrap returns the concrete value in an interface known to hold a t.
func (l *lower) unwrap(x ir.Expr, t types.Type) ir.Expr {
	if !isInterface(t) && l.wraps(t) {
		return &ir.Member{X: x, Name: "$v"}
	}
	return x
}

// typeTest lowers a check of whether an interface holds a type.
func (l *lower) typeTest(x ir.Expr, t types.Type, n ast.Node) ir.Expr {
	if tp := typeParam(t); tp != nil {
		return &ir.TypeTest{X: x, Class: l.hiddenLocal(tp, "type", "")}
	}
	if isInterface(t) {
		var methods []ir.Method
		for m := range t.Underlying().(*types.Interface).Methods() {
			methods = append(methods, ir.Method{Name: m.Name(), Sig: methodSig(m, m.Signature()), Async: l.methodDirective(m, "async")})
		}
		if len(methods) == 0 {
			return &ir.Binary{Op: "!=", X: x, Y: &ir.Null{}}
		}
		return &ir.TypeTest{X: x, Methods: methods, Pos: n.Pos()}
	}
	elem, isPtr := deref(t)
	n2 := namedType(elem)
	if n2 != nil {
		if l.isStdWithoutVersion(elem) || l.structType(elem) == nil && isPtr {
			l.errorf(n, "cannot check for type %s", l.typeName(t))
			return &ir.Lit{Text: "false"}
		}
		ti := l.typeInfo(elem)
		if !ti.Typed {
			l.errorf(n, "%s does not support type checks; add //js:typed", l.typeName(elem))
			return &ir.Lit{Text: "false"}
		}
		if ti.Struct != nil && ti.PtrForm != isPtr {
			want := l.typeName(elem)
			if ti.PtrForm {
				want = "*" + want
			}
			l.errorf(n, "type checks for %s must use %s", l.typeName(elem), want)
			return &ir.Lit{Text: "false"}
		}
		return &ir.TypeTest{X: x, Type: ti}
	}
	if b, ok := t.(*types.Basic); ok {
		switch {
		case b.Info()&types.IsString != 0:
			return &ir.TypeTest{X: x, Typeof: "string"}
		case b.Info()&types.IsBoolean != 0:
			return &ir.TypeTest{X: x, Typeof: "boolean"}
		case b.Info()&types.IsNumeric != 0:
			l.errorf(n, "cannot check for numeric type %s", b.Name())
			return &ir.Lit{Text: "false"}
		}
	}
	l.errorf(n, "cannot check for type %s", l.typeName(t))
	return &ir.Lit{Text: "false"}
}

// useType records a type declared in this package, and builds the class methods
// that interfaces call.
func (l *lower) useType(t types.Type) {
	if l.structType(t) == nil && !l.wraps(t) {
		return
	}
	ti := l.typeInfo(t)
	l.pkg.types = append(l.pkg.types, ti)
	ti.Forwarders = nil
	for _, c := range ti.Codecs() {
		if c.CreatedIn != l.pkg {
			c.Decl = nil
		}
	}
	named := namedType(t)
	var this ir.Expr = &ir.Global{Name: "this"}
	recv := types.Type(types.NewPointer(named))
	if ti.Struct == nil {
		this = &ir.Member{X: this, Name: "$v"}
		recv = named
	}
	outer := l.fn
	l.fn = &funcCtx{name: "forwarder", facts: &funcFacts{Hidden: map[hiddenArg]bool{}, WritesParam: map[int]bool{}, Stores: map[int]bool{}, Compares: map[int]bool{}, Boxes: map[int]bool{}, Keeps: map[int]bool{}, Tasks: map[int]bool{}}}
	for tp := range named.TypeParams().TypeParams() {
		l.fn.tparams = append(l.fn.tparams, tp)
	}
	l.fn.hidden = map[hiddenArg]*ir.Local{}
	quiet := l.quiet
	l.quiet = true
	for sel := range types.NewMethodSet(recv).Methods() {
		fn := sel.Obj().(*types.Func)
		sig := sel.Type().(*types.Signature)
		if sig.TypeParams().Len() > 0 {
			continue // interfaces cannot have generic methods
		}
		changed := l.changed
		f := l.wrapFunc(sig, func(args []ir.Expr) ir.Expr { return l.methodCall(nil, this, sel, fn, nil, args, ir.Layout{}) })
		l.changed = changed
		// Only return if there is something to return.
		if n := len(f.Body); n == 0 {
			// Nothing to do.
		} else if ret, ok := f.Body[n-1].(*ir.Return); ok && sig.Results().Len() == 0 && !l.calleeAsync {
			f.Body[len(f.Body)-1] = &ir.ExprStmt{X: ret.X}
		}
		m := ir.Method{Name: fn.Name(), Sig: methodSig(fn, sig), Async: l.calleeAsync}
		ti.Forwarders = append(ti.Forwarders, &ir.Forwarder{Method: m, Func: f})
	}
	l.quiet = quiet
	l.fn = outer
}
