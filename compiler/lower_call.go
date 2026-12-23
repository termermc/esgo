package compiler

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"
)

func (l *lower) builtinName(call *ast.CallExpr) string {
	id, ok := ast.Unparen(call.Fun).(*ast.Ident)
	if !ok {
		return ""
	}
	if b, ok := l.info.Uses[id].(*types.Builtin); ok {
		return b.Name()
	}
	return ""
}

// call lowers a call. stmt is set if its result is not used, in which case the
// result may be nil.
func (l *lower) call(call *ast.CallExpr, stmt bool) Expr {
	fun := ast.Unparen(call.Fun)
	if l.info.Types[fun].IsType() {
		return l.conversion(call)
	}
	if name := l.builtinName(call); name != "" {
		return l.builtin(call, name)
	}
	layout := l.layout(call.Lparen, call.Args, call.Rparen)
	fn := calledFunc(l.info, call)
	sig, _ := l.info.TypeOf(fun).Underlying().(*types.Signature)
	if sig == nil {
		return l.unsupported(call, "this call")
	}

	if fn == nil {
		// A function value.
		l.checkSubsliceArgs(call, nil, 0)
		args := l.args(call, sig, l.asyncValue(fun), nil)
		async := l.asyncValue(fun)
		l.calleeAsync = async
		return l.awaitIf(&Call{Fun: l.expr(fun), Args: args, Layout: layout}, async, call)
	}
	if fn.Pkg() != nil {
		switch fn.Pkg().Path() {
		case "syscall/js":
			return l.jsCall(call, fn, layout)
		case metaPath:
			return l.metaCall(call, fn)
		}
	}
	var targs *types.TypeList
	id := fun
	switch f := id.(type) {
	case *ast.IndexExpr:
		id = ast.Unparen(f.X)
	case *ast.IndexListExpr:
		id = ast.Unparen(f.X)
	}
	sel, isSel := id.(*ast.SelectorExpr)
	switch f := id.(type) {
	case *ast.Ident:
		targs = l.info.Instances[f].TypeArgs
	case *ast.SelectorExpr:
		targs = l.info.Instances[f.Sel].TypeArgs
	}

	if isSel && l.info.Selections[sel] != nil {
		s := l.info.Selections[sel]
		if s.Kind() == types.MethodExpr {
			async := l.asyncValue(sel)
			l.calleeAsync = async
			return l.awaitIf(&Call{Fun: l.selector(sel), Args: l.args(call, sig, async, nil), Layout: layout}, async, call)
		}
		if targs.Len() > 0 {
			return l.unsupported(call, "generic methods")
		}
		if typeParam(s.Recv()) == nil && !l.checkStd(call, fn) {
			return &Undefined{}
		}
		if fn.Pkg() != nil && fn.Pkg().Path() == "time" && fn.Name() == "Stop" && !stmt {
			return l.unsupported(call, "using the result of Timer.Stop")
		}
		l.checkSubsliceArgs(call, fn, 0)
		facts := l.factsFor(funcKey(fn))
		return l.methodCall(call, l.recvExpr(sel, s, fn), s, fn, l.args(call, sig, facts.Async, facts.Keeps), layout)
	}

	if !l.checkStd(call, fn) {
		return &Undefined{}
	}
	if x, ok := l.specialCall(call, fn); ok {
		return x
	}
	l.checkSubsliceArgs(call, fn, 0)
	facts := l.factsFor(funcKey(fn))
	return l.staticCall(call, fn, l.args(call, sig, facts.Async, facts.Keeps), targs, layout)
}

// specialCall handles standard functions that need compile-time information.
func (l *lower) specialCall(call *ast.CallExpr, fn *types.Func) (Expr, bool) {
	switch fn.Pkg().Path() + "." + fn.Name() {
	case "strings.Split", "strings.ReplaceAll":
		// An empty separator means every character, which JavaScript splits
		// differently.
		v := l.info.Types[call.Args[1]].Value
		if v == nil || v.Kind() != constant.String || constant.StringVal(v) == "" {
			return l.unsupported(call, displayName(l.src, fn)+" with a separator that is empty or not constant"), true
		}
	case "encoding/json.Unmarshal":
		return l.unmarshal(call), true
	case "slices.Clone":
		s, ok := core(l.info.TypeOf(call.Args[0])).(*types.Slice)
		if !ok {
			break
		}
		if facts, i := l.tparamIndex(s.Elem()); facts != nil {
			l.setInt(facts.Stores, i)
		}
		if l.copied(s.Elem()) {
			return l.copyElems(l.expr(call.Args[0]), s.Elem()), true
		}
	}
	return nil, false
}

// copyElems copies a slice of structs or arrays.
func (l *lower) copyElems(x Expr, elem types.Type) Expr {
	item := &Local{Name: "x"}
	return &Call{Fun: &Member{X: x, Name: "map"}, Args: []Expr{&Func{
		Params: []*Local{item}, OneLine: true, Body: []Stmt{&Return{&Copy{&LocalRef{item}, elem}}},
	}}}
}

// recvExpr lowers the receiver of a method call.
func (l *lower) recvExpr(sel *ast.SelectorExpr, s *types.Selection, fn *types.Func) Expr {
	if len(s.Index()) == 1 && !isInterface(s.Recv()) && typeParam(s.Recv()) == nil {
		_, ptrRecv := deref(fn.Signature().Recv().Type())
		_, isPtr := deref(s.Recv())
		if ptrRecv && !isPtr {
			return l.address(sel.X)
		}
	}
	return l.base(sel.X)
}

// methodCall calls a method, given its receiver expression and lowered arguments.
func (l *lower) methodCall(n ast.Node, x Expr, sel *types.Selection, fn *types.Func, args []Expr, layout Layout) Expr {
	index := sel.Index()
	x, t := l.path(x, sel.Recv(), index[:len(index)-1])

	if tp := typeParam(t); tp != nil {
		l.calleeAsync = false
		return &Call{Fun: l.hiddenLocal(tp, "method", fn.Name()), Args: append([]Expr{x}, args...), Layout: shift(layout)}
	}
	if isInterface(t) {
		async := l.methodDirective(fn, "async")
		l.calleeAsync = async
		x := &IfaceCall{X: x, Name: fn.Name(), Method: methodKey(fn), Args: args, Layout: layout}
		if !async || l.noAwait {
			return x
		}
		l.markAsync(nodeOr(n, l.fn.node), fn.Name())
		return &Await{x}
	}
	elem, isPtr := deref(t)
	if _, ptrRecv := deref(fn.Signature().Recv().Type()); !ptrRecv && isPtr {
		x = l.deref(x, elem)
	}
	if c, ok := x.(*Copy); ok {
		x = c.X
	}
	var targs *types.TypeList
	if named := namedType(elem); named != nil {
		targs = named.TypeArgs()
		if targs == nil && named.TypeParams().Len() > 0 {
			// Inside the generic type itself, as in a forwarder.
			targs = nil
		}
	}
	return l.staticCall(n, fn, append([]Expr{x}, args...), targs, shift(layout))
}

func nodeOr(n, other ast.Node) ast.Node {
	if n != nil {
		return n
	}
	return other
}

// shift adds a receiver to the start of an argument layout.
func shift(l Layout) Layout {
	if len(l.NL) == 0 {
		return l
	}
	return Layout{NL: append([]bool{false}, l.NL...), Close: l.Close}
}

// staticCall calls a known function. args includes the receiver.
func (l *lower) staticCall(n ast.Node, fn *types.Func, args []Expr, targs *types.TypeList, layout Layout) Expr {
	fn = fn.Origin()
	facts := l.factsFor(funcKey(fn))
	hidden := l.hiddenArgs(n, fn, facts, targs)
	if len(hidden) > 0 {
		at := len(args)
		if sig := fn.Signature(); sig.Variadic() {
			at = sig.Params().Len() - 1
			if sig.Recv() != nil {
				at++
			}
		}
		args = slices.Insert(slices.Clone(args), at, hidden...)
		if len(layout.NL) > 0 {
			layout.NL = slices.Insert(slices.Clone(layout.NL), at, make([]bool, len(hidden))...)
		}
	}
	l.calleeAsync = facts.Async
	if facts.Inline != nil && !(l.noAwait && facts.Async) {
		if x, ok := l.inlineCall(facts.Inline, args); ok {
			if facts.Async && n != nil {
				l.markAsync(n, displayName(l.src, fn))
			}
			return x
		}
	}
	x := &Call{Fun: l.funcRef(fn), Args: args, Layout: layout}
	if !facts.Async || l.noAwait {
		return x
	}
	l.markAsync(nodeOr(n, l.fn.node), displayName(l.src, fn))
	return &Await{x}
}

// hiddenArgs returns the hidden arguments for calling a generic function.
func (l *lower) hiddenArgs(n ast.Node, fn *types.Func, facts *FuncFacts, targs *types.TypeList) []Expr {
	if targs.Len() == 0 {
		return nil
	}
	at := nodeOr(n, l.fn.node)
	for i := range targs.Len() {
		t := targs.At(i)
		if tp := typeParam(t); tp != nil {
			if f, j := l.tparamIndex(tp); f != nil {
				for _, m := range [][2]map[int]bool{{facts.Stores, f.Stores}, {facts.Compares, f.Compares}, {facts.Boxes, f.Boxes}} {
					if m[0][i] {
						l.setInt(m[1], j)
					}
				}
			}
			continue
		}
		if tparams := fn.Origin().Signature().TypeParams(); i < tparams.Len() {
			l.checkReadonlyMethods(at, t, tparams.At(i).Constraint())
		}
		name := displayName(l.src, fn)
		if facts.Stores[i] && l.copied(t) {
			l.errorf(at, "%s keeps values of type %s without copying them; use pointers, or add //js:ref to the type", name, l.typeName(t))
		}
		if facts.Compares[i] && (l.structType(t) != nil || isInterface(t)) {
			l.errorf(at, "%s compares values of type %s, which is not supported yet", name, l.typeName(t))
		}
		if facts.Boxes[i] {
			elem, _ := deref(t)
			if l.wraps(t) || l.structType(elem) != nil && namedType(elem) != nil {
				l.errorf(at, "%s converts values of type %s to an interface, which is not supported yet", name, l.typeName(t))
			}
		}
	}
	var out []Expr
	for _, h := range sortedHidden(facts.Hidden) {
		if h.param >= targs.Len() {
			continue
		}
		t := targs.At(h.param)
		if tp := typeParam(t); tp != nil {
			out = append(out, l.hiddenLocal(tp, h.kind, h.name))
			continue
		}
		switch h.kind {
		case "zero":
			out = append(out, l.zeroFunc(t, at))
		case "boxed":
			out = append(out, l.boxFlag(t))
		case "type":
			out = append(out, l.classArg(t, at))
		case "json":
			if l.structType(t) == nil || l.typeInfo(t).Sym == nil {
				out = append(out, l.unsupported(at, "decoding JSON into something other than a named struct"))
				continue
			}
			out = append(out, l.fromJSON(t, at))
		case "method":
			out = append(out, l.methodArg(t, h.name, fn, h.param, at))
		}
	}
	return out
}

// classArg returns the class that a generic function uses to check for t.
func (l *lower) classArg(t types.Type, n ast.Node) Expr {
	elem, _ := deref(t)
	if l.structType(elem) == nil || namedType(elem) == nil {
		return l.unsupported(n, "checking for "+l.typeName(t)+" in a generic function")
	}
	test, ok := l.typeTest(&Null{}, t, n).(*TypeTest)
	if !ok || test.Type == nil {
		return &Undefined{}
	}
	return &SymRef{test.Type.Sym}
}

// methodArg returns a function that calls a method of t.
func (l *lower) methodArg(t types.Type, name string, callee *types.Func, param int, n ast.Node) Expr {
	obj, index, indirect := types.LookupFieldOrMethod(t, true, l.src.types, name)
	fn, ok := obj.(*types.Func)
	if !ok {
		return l.unsupported(n, "method "+name)
	}
	_ = indirect
	if !isInterface(t) && !l.checkStd(n, fn) {
		return &Undefined{}
	}
	facts := l.factsFor(funcKey(fn))
	async := facts.Async
	if isInterface(t) {
		async = l.methodDirective(fn, "async")
	}
	if async {
		l.errorf(n, "async method %s used where %s expects a sync method", displayName(l.src, fn), displayName(l.src, callee))
	}
	elem, isPtr := deref(t)
	_, ptrRecv := (types.Type)(nil), false
	if fn.Signature().Recv() != nil {
		_, ptrRecv = deref(fn.Signature().Recv().Type())
	}
	sameRecv := isPtr == ptrRecv || !l.needsBox(elem)
	if !isInterface(t) && len(index) == 1 && len(facts.Hidden) == 0 && facts.Inline == nil && sameRecv {
		return &SymRef{l.funcSym(fn)}
	}
	recv := &Local{Name: "x"}
	var sel *types.Selection
	for s := range types.NewMethodSet(t).Methods() {
		if s.Obj().Name() == name {
			sel = s
		}
	}
	if sel == nil {
		return l.unsupported(n, "method "+name)
	}
	f := l.wrapFunc(sel.Type().(*types.Signature), func(args []Expr) Expr {
		return l.methodCall(n, &LocalRef{recv}, sel, fn, args, Layout{})
	})
	f.Params = append([]*Local{recv}, f.Params...)
	return f
}

// args lowers and converts the arguments of a call. Structs are not copied,
// because a function copies its parameters if it modifies them. The exception is
// the parameters in keeps, which a generic function keeps but cannot copy.
func (l *lower) args(call *ast.CallExpr, sig *types.Signature, async bool, keeps map[int]bool) []Expr {
	params := sig.Params()
	if len(call.Args) == 1 && params.Len() > 1 || len(call.Args) == 1 && isTuple(l.info.TypeOf(call.Args[0])) {
		if have, ok := l.info.TypeOf(call.Args[0]).(*types.Tuple); ok {
			for i := range have.Len() {
				pt := params.At(min(i, params.Len()-1)).Type()
				if sig.Variadic() && i >= params.Len()-1 {
					pt = pt.(*types.Slice).Elem()
				}
				if isInterface(pt) && !isInterface(have.At(i).Type()) {
					l.unsupported(call, "passing several results that become interfaces")
				}
			}
			return []Expr{&Spread{l.expr(call.Args[0])}}
		}
	}
	var out []Expr
	for i, arg := range call.Args {
		var t types.Type
		switch {
		case sig.Variadic() && i >= params.Len()-1 && call.Ellipsis.IsValid():
			out = append(out, &Spread{l.expr(arg)})
			continue
		case sig.Variadic() && i >= params.Len()-1:
			t = params.At(params.Len() - 1).Type().(*types.Slice).Elem()
		default:
			t = params.At(i).Type()
		}
		from := l.info.TypeOf(arg)
		variadic := sig.Variadic() && i >= params.Len()-1
		if keeps[i] && !variadic {
			out = append(out, l.store(arg, t))
			continue
		}
		if (isInterface(t) || variadic) && from != nil && l.copied(from) {
			// Go copies variadic arguments into a new slice.
			out = append(out, l.store(arg, t))
			continue
		}
		if async && from != nil && l.copied(from) && !l.isFresh(arg) && !l.stable(arg) {
			l.unsupported(arg, "passing a struct that could change to an async function")
		}
		out = append(out, l.convert(arg, l.expr(arg), t))
	}
	return out
}

func isTuple(t types.Type) bool {
	_, ok := t.(*types.Tuple)
	return ok
}

// stdWrites holds standard functions that write to their first argument.
var stdWrites = map[string]bool{
	"slices.Sort": true, "slices.SortFunc": true, "slices.SortStableFunc": true, "slices.Reverse": true,
	"sort.Ints": true, "sort.Strings": true, "sort.Float64s": true, "sort.Slice": true, "sort.SliceStable": true,
	"slices.Delete": true, "slices.Insert": true,
}

// checkSubsliceArgs reports subslices that are passed to functions that write to
// them, or that might.
func (l *lower) checkSubsliceArgs(call *ast.CallExpr, fn *types.Func, offset int) {
	for i, arg := range call.Args {
		name, isSub := l.subslice(arg)
		writes := false
		if fn != nil {
			writes = l.factsFor(funcKey(fn)).WritesParam[i]
			if fn.Pkg() != nil && i == 0 && stdWrites[fn.Pkg().Path()+"."+fn.Name()] {
				writes = true
			}
		}
		if writes {
			l.recordParamWrite(arg)
			_, isCall := ast.Unparen(arg).(*ast.CallExpr)
			_, isLit := ast.Unparen(arg).(*ast.CompositeLit)
			if call.Ellipsis.IsValid() && i == len(call.Args)-1 && !isCall && !isLit {
				// A rest parameter is always a new array.
				l.errorf(arg, "%s writes to its variadic parameter, which would not change this slice; use slices.Clone", displayName(l.src, fn))
				continue
			}
		}
		if !isSub {
			continue
		}
		if writes {
			l.errorf(arg, "%s writes to subslice%s; use slices.Clone", displayName(l.src, fn), name)
			continue
		}
		dynamic := fn == nil
		if fn != nil && fn.Signature().Recv() != nil {
			dynamic = isInterface(fn.Signature().Recv().Type())
		}
		if dynamic {
			l.errorf(arg, "cannot tell whether this call writes to subslice%s; use slices.Clone", name)
		}
	}
}

// inlineCall replaces a call with the body of a //js:inline function. It reports
// false if that could change what the program does.
func (l *lower) inlineCall(body *inlineBody, args []Expr) (Expr, bool) {
	params := body.params
	if body.rest {
		n := len(params) - 1
		if len(args) == n+1 {
			if s, ok := args[n].(*Spread); ok {
				args = append(slices.Clone(args[:n]), s.X)
			} else {
				args = append(slices.Clone(args[:n]), &Array{Elems: args[n:]})
			}
		} else {
			args = append(slices.Clone(args[:n]), &Array{Elems: slices.Clone(args[n:])})
		}
	}
	if len(params) != len(args) {
		return nil, false
	}
	var root any = body.result
	if body.stmt != nil {
		root = body.stmt
	}
	subst := map[*Local]Expr{}
	var order []int
	impure := 0
	for i, p := range params {
		subst[p] = args[i]
		uses := countLocal(root, p)
		pure := isPure(args[i])
		if !pure {
			impure++
		}
		switch {
		case isConstant(args[i]):
		case uses == 0 && pure:
		case uses == 1:
			if _, isFunc := args[i].(*Func); !isFunc && inNestedFunc(root, p) && !l.isConstLocal(args[i]) {
				return nil, false
			}
			order = append(order, i)
		case l.isConstLocal(args[i]):
		default:
			return nil, false
		}
	}
	if impure > 1 {
		// Several arguments have effects, so they must keep their order.
		var seen []int
		walk(root, func(n any) bool {
			if ref, ok := n.(*LocalRef); ok {
				if i := slices.Index(params, ref.Local); i >= 0 && !isPure(args[i]) {
					seen = append(seen, i)
				}
			}
			return true
		})
		if !slices.IsSorted(seen) || len(seen) != impure {
			return nil, false
		}
	}
	_ = order
	if body.stmt != nil {
		switch s := simplify(clone(body.stmt, subst)).(type) {
		case *ExprStmt:
			return s.X, true
		default:
			l.lastInline = s
			return nil, true
		}
	}
	return simplify(clone(body.result, subst)), true
}

// isConstLocal reports whether x is a variable that is never reassigned.
func (l *lower) isConstLocal(x Expr) bool {
	switch x := x.(type) {
	case *LocalRef:
		v := l.varOf[x.Local]
		if v == nil {
			return !x.Local.Reassigned
		}
		vi := l.vars[v]
		return vi == nil || vi.assigns == 0 && !vi.addrTaken && !vi.appended
	case *Global:
		return true
	}
	return false
}

func isConstant(x Expr) bool {
	switch x.(type) {
	case *Lit, *StrLit, *Null, *Undefined, *SymRef:
		return true
	}
	return false
}

func countLocal(n any, l *Local) int {
	count := 0
	walk(n, func(n any) bool {
		if ref, ok := n.(*LocalRef); ok && ref.Local == l {
			count++
		}
		return true
	})
	return count
}

func inNestedFunc(n any, l *Local) bool {
	found := false
	walk(n, func(n any) bool {
		if f, ok := n.(*Func); ok {
			if countLocal(f, l) > 0 {
				found = true
			}
			return false
		}
		return true
	})
	return found
}

// isPure reports whether evaluating x has no effect.
func isPure(x Expr) bool {
	pure := true
	walk(x, func(n any) bool {
		switch n := n.(type) {
		case *Call, *IfaceCall, *Await:
			pure = false
		case *NewExpr:
			if g, ok := n.Fun.(*Global); !ok || g.Name != "Map" && g.Name != "Array" {
				pure = false
			}
		case *Func:
			return false
		}
		return pure
	})
	return pure
}

// simplify tidies the result of inlining a function.
func simplify(n any) any {
	return rewrite(n, func(x Expr) Expr {
		switch x := x.(type) {
		case *Member:
			if c, ok := x.X.(*Copy); ok {
				x.X = c.X
			}
		case *Binary:
			a, okA := number(x.X)
			b, okB := number(x.Y)
			if okA && okB {
				switch x.Op {
				case "+":
					return &Lit{formatFloat(a + b)}
				case "-":
					return &Lit{formatFloat(a - b)}
				case "*":
					return &Lit{formatFloat(a * b)}
				case "/":
					if b != 0 {
						return &Lit{formatFloat(a / b)}
					}
				}
			}
			if okB && b == 0 && x.Op == "-" {
				return x.X
			}
		case *Call:
			// A zero value for a hidden argument: (() => 0)().
			if f, ok := x.Fun.(*Func); ok && f.OneLine && !f.Async && len(f.Params) == 0 && len(x.Args) == 0 && len(f.Body) == 1 {
				if ret, ok := f.Body[0].(*Return); ok && ret.X != nil {
					return ret.X
				}
			}
			// slices.Clone(s[1:3]) is already a copy.
			if m, ok := x.Fun.(*Member); ok && m.Name == "slice" && len(x.Args) == 0 {
				if inner, ok := m.X.(*Call); ok {
					if im, ok := inner.Fun.(*Member); ok && im.Name == "slice" {
						return inner
					}
				}
			}
		}
		return x
	})
}

func number(x Expr) (float64, bool) {
	lit, ok := x.(*Lit)
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(lit.Text, 64)
	return f, err == nil
}

// conversion lowers T(x).
func (l *lower) conversion(call *ast.CallExpr) Expr {
	arg := call.Args[0]
	to, from := l.info.TypeOf(call), l.info.TypeOf(arg)
	if isInterface(to) {
		return l.store(arg, to)
	}
	for _, t := range []types.Type{to, from} {
		if b, ok := t.Underlying().(*types.Basic); ok && b.Kind() == types.UnsafePointer {
			l.errorf(call, "unsafe is not supported by esgo")
			return &Undefined{}
		}
	}
	x := l.expr(arg)
	if typeParam(to) != nil || typeParam(from) != nil {
		tp := typeParam(to)
		if tp != nil {
			if ints, _ := typeSet(tp); ints && isFloat(from) {
				return l.unsupported(call, "converting a float to a type parameter")
			}
		}
		return x
	}
	ut, uf := to.Underlying(), from.Underlying()
	if isString(to) {
		switch {
		case isInteger(from):
			return &Call{Fun: &Member{X: &Global{"String"}, Name: "fromCodePoint"}, Args: []Expr{x}}
		case isString(from):
			return x
		}
		if s, ok := uf.(*types.Slice); ok {
			if isByte(s.Elem()) {
				return &Call{Fun: &Polyfill{"decodeUTF8"}, Args: []Expr{x}}
			}
			return &Call{Fun: &Member{X: &Global{"String"}, Name: "fromCodePoint"}, Args: []Expr{&Spread{x}}}
		}
	}
	if s, ok := ut.(*types.Slice); ok && isString(from) {
		if isByte(s.Elem()) {
			return &Call{Fun: &Polyfill{"encodeUTF8"}, Args: []Expr{x}}
		}
		c := &Local{Name: "c"}
		return &Call{Fun: &Member{X: &Global{"Array"}, Name: "from"}, Args: []Expr{x, &Func{
			Params: []*Local{c}, OneLine: true,
			Body: []Stmt{&Return{&Call{Fun: &Member{X: &LocalRef{c}, Name: "codePointAt"}, Args: []Expr{&Lit{"0"}}}}},
		}}}
	}
	if isInteger(to) {
		if isFloat(from) {
			return &Call{Fun: &Member{X: &Global{"Math"}, Name: "trunc"}, Args: []Expr{x}}
		}
		if narrows(ut.(*types.Basic).Kind(), uf.(*types.Basic).Kind()) {
			return l.unsupported(call, "converting to a smaller integer type")
		}
	}
	if b, ok := ut.(*types.Basic); ok && b.Kind() == types.Float32 && !isInteger(from) {
		return &Call{Fun: &Member{X: &Global{"Math"}, Name: "fround"}, Args: []Expr{x}}
	}
	if l.structType(to) != nil && l.typeInfo(to) != l.typeInfo(from) {
		return l.unsupported(call, "converting between struct types")
	}
	if _, ok := ut.(*types.Slice); ok {
		if _, ok := uf.(*types.Array); ok {
			return l.unsupported(call, "converting an array")
		}
	}
	return l.convert(arg, x, to)
}

func isByte(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Kind() == types.Uint8
}

// narrows reports whether converting between integer types would need to wrap.
// int32 is excluded, since rune arithmetic is common and rarely overflows.
func narrows(to, from types.BasicKind) bool {
	size := map[types.BasicKind]int{types.Int8: 8, types.Uint8: 8, types.Int16: 16, types.Uint16: 16, types.Int32: 32, types.Uint32: 32}
	signed := func(k types.BasicKind) bool { return k >= types.Int && k <= types.Int64 }
	t, ok := size[to]
	if !ok || to == types.Int32 {
		return false
	}
	f, ok := size[from]
	if !ok {
		return true
	}
	return f > t || f == t && signed(from) != signed(to) || signed(from) && !signed(to)
}

func (l *lower) builtin(call *ast.CallExpr, name string) Expr {
	for _, a := range call.Args {
		if isTuple(l.info.TypeOf(a)) {
			return l.unsupported(call, "passing several results to "+name)
		}
	}
	arg := func(i int) Expr { return l.expr(call.Args[i]) }
	switch name {
	case "len":
		x := arg(0)
		t := core(l.info.TypeOf(call.Args[0]))
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem().Underlying()
		}
		switch t.(type) {
		case *types.Map:
			if l.isNotNull(call.Args[0]) {
				return &Member{X: x, Name: "size"}
			}
			return &Binary{"??", &Member{X: x, Name: "size", Optional: true}, &Lit{"0"}}
		}
		return &Member{X: x, Name: "length"}
	case "append":
		elems := l.appendArgs(call)
		base := arg(0)
		if a, ok := base.(*Array); ok && len(a.Elems) == 0 {
			return &Array{Elems: elems}
		}
		return &Array{Elems: append([]Expr{&Spread{base}}, elems...)}
	case "make":
		return l.makeCall(call)
	case "new":
		if !l.info.Types[call.Args[0]].IsType() {
			t := l.info.TypeOf(call).Underlying().(*types.Pointer).Elem()
			x := l.store(call.Args[0], t)
			if l.needsBox(t) {
				return l.toPtr(x, t)
			}
			return x
		}
		t := l.info.TypeOf(call.Args[0])
		if l.needsBox(t) {
			return l.toPtr(l.zero(t, call), t)
		}
		return l.zero(t, call)
	case "min", "max":
		if isString(l.info.TypeOf(call)) || typeParam(l.info.TypeOf(call)) != nil {
			return l.unsupported(call, name+" of this type")
		}
		args := make([]Expr, len(call.Args))
		for i := range args {
			args[i] = arg(i)
		}
		return &Call{Fun: &Member{X: &Global{"Math"}, Name: name}, Args: args}
	case "copy":
		if name, ok := l.subslice(call.Args[0]); ok {
			l.errorf(call, "copy writes to subslice%s; use slices.Clone", name)
		}
		if s, ok := core(l.info.TypeOf(call.Args[0])).(*types.Slice); ok && l.copied(s.Elem()) {
			return l.unsupported(call, "copy with structs")
		}
		if isString(l.info.TypeOf(call.Args[1])) {
			return l.unsupported(call, "copy from a string")
		}
		l.recordParamWrite(call.Args[0])
		return &Call{Fun: &Polyfill{"copySlice"}, Args: []Expr{arg(0), arg(1)}}
	case "recover":
		if l.fn.state == nil {
			return l.unsupported(call, "recover outside a deferred function literal")
		}
		return &Call{Fun: &Member{X: &LocalRef{l.fn.state}, Name: "recover"}}
	}
	return l.unsupported(call, name)
}

// builtinStmt lowers a call to a builtin function as a statement.
func (l *lower) builtinStmt(call *ast.CallExpr, name string) Expr {
	switch name {
	case "println", "print":
		if name == "print" {
			return l.unsupported(call, "print; use println")
		}
		args := make([]Expr, len(call.Args))
		for i, a := range call.Args {
			args[i] = l.expr(a)
			if isTuple(l.info.TypeOf(a)) {
				args[i] = &Spread{args[i]}
			}
			if s, ok := args[i].(*StrLit); ok && i == 0 && len(call.Args) > 1 {
				// console.log treats % in its first argument as a format.
				args[i] = &StrLit{strings.ReplaceAll(s.Value, "%", "%%")}
			}
		}
		return &Call{Fun: &Member{X: &Global{"console"}, Name: "log"}, Args: args, Layout: l.layout(call.Lparen, call.Args, call.Rparen)}
	case "panic":
		l.emit(&Panic{l.store(call.Args[0], types.NewInterfaceType(nil, nil))})
		return nil
	case "delete":
		if isTuple(l.info.TypeOf(call.Args[0])) {
			return l.unsupported(call, "passing several results to delete")
		}
		m := core(l.info.TypeOf(call.Args[0])).(*types.Map)
		if pkg := l.foreignVar(call.Args[0]); pkg != "" {
			l.errorf(call, "cannot modify variable of package %s", pkg)
		}
		return &Call{Fun: &Member{X: l.expr(call.Args[0]), Name: "delete", Optional: !l.isNotNull(call.Args[0])}, Args: []Expr{l.value(call.Args[1], m.Key())}}
	case "clear":
		if pkg := l.foreignVar(call.Args[0]); pkg != "" {
			l.errorf(call, "cannot modify variable of package %s", pkg)
		}
		if _, ok := core(l.info.TypeOf(call.Args[0])).(*types.Map); !ok {
			return l.unsupported(call, "clearing a slice")
		}
		return &Call{Fun: &Member{X: l.expr(call.Args[0]), Name: "clear", Optional: !l.isNotNull(call.Args[0])}}
	case "close":
		return &Call{Fun: &Member{X: l.expr(call.Args[0]), Name: "close"}}
	}
	return l.builtin(call, name)
}

func (l *lower) appendArgs(call *ast.CallExpr) []Expr {
	s, ok := core(l.info.TypeOf(call.Args[0])).(*types.Slice)
	if !ok {
		s, ok = core(l.info.TypeOf(call)).(*types.Slice)
	}
	if !ok {
		return []Expr{l.unsupported(call, "this append")}
	}
	if call.Ellipsis.IsValid() {
		if isString(l.info.TypeOf(call.Args[1])) {
			return []Expr{&Spread{&Call{Fun: &Polyfill{"encodeUTF8"}, Args: []Expr{l.expr(call.Args[1])}}}}
		}
		if _, ok := core(l.info.TypeOf(call.Args[1])).(*types.Slice); !ok {
			return []Expr{l.unsupported(call, "appending a type parameter")}
		}
		x := l.expr(call.Args[1])
		if tp := typeParam(s.Elem()); tp != nil {
			if facts, i := l.tparamIndex(tp); facts != nil {
				l.setInt(facts.Stores, i)
			}
		}
		if l.copied(s.Elem()) {
			x = l.copyElems(x, s.Elem())
		}
		return []Expr{&Spread{x}}
	}
	var out []Expr
	for _, a := range call.Args[1:] {
		out = append(out, l.store(a, s.Elem()))
	}
	return out
}

func (l *lower) makeCall(call *ast.CallExpr) Expr {
	t := l.info.TypeOf(call)
	switch u := core(t).(type) {
	case *types.Map:
		return &NewExpr{Fun: &Global{"Map"}}
	case *types.Slice:
		if v := l.info.Types[call.Args[1]].Value; v != nil {
			if n, _ := constant.Int64Val(constant.ToInt(v)); n == 0 {
				return &Array{}
			}
		}
		return l.filled(l.expr(call.Args[1]), u.Elem(), call)
	case *types.Chan:
		var size Expr = &Lit{"0"}
		if len(call.Args) > 1 {
			size = l.expr(call.Args[1])
		}
		return &NewExpr{Fun: &Polyfill{"Chan"}, Args: []Expr{size, l.zeroFunc(u.Elem(), call)}}
	}
	return l.unsupported(call, "make with this type")
}

// metaPush lowers meta.Push(&s, items...).
func (l *lower) metaPush(call *ast.CallExpr) {
	u, ok := ast.Unparen(call.Args[0]).(*ast.UnaryExpr)
	if !ok || u.Op != token.AND {
		l.unsupported(call, "meta.Push with something other than &slice")
		return
	}
	l.checkWrite(u.X)
	target := l.expr(u.X)
	var elems []Expr
	if call.Ellipsis.IsValid() {
		elems = []Expr{&Spread{l.expr(call.Args[1])}}
	} else {
		s := core(l.info.TypeOf(u.X)).(*types.Slice)
		for _, a := range call.Args[1:] {
			elems = append(elems, l.store(a, s.Elem()))
		}
	}
	l.emit(&Append{Target: target, Slice: target, Elems: elems, Push: true})
}

// metaCall lowers a call to the meta package.
func (l *lower) metaCall(call *ast.CallExpr, fn *types.Func) Expr {
	id := ast.Unparen(call.Fun)
	switch f := id.(type) {
	case *ast.IndexExpr:
		id = f.X
	case *ast.IndexListExpr:
		id = f.X
	}
	var targs *types.TypeList
	switch f := ast.Unparen(id).(type) {
	case *ast.SelectorExpr:
		targs = l.info.Instances[f.Sel].TypeArgs
	case *ast.Ident:
		targs = l.info.Instances[f].TypeArgs
	}
	switch fn.Name() {
	case "Await":
		l.markAsync(call, "meta.Await")
		return &Await{l.expr(call.Args[0])}
	case "TryAwait":
		l.markAsync(call, "meta.TryAwait")
		return &Await{&Call{Fun: &Polyfill{"tryAwait"}, Args: []Expr{l.expr(call.Args[0]), l.zeroFunc(targs.At(0), call)}}}
	case "Async":
		if lit, ok := ast.Unparen(call.Args[0]).(*ast.FuncLit); ok {
			f := l.funcLit(lit, false)
			f.Async = true
			return &Call{Fun: f}
		}
		return &Call{Fun: &Func{Async: true, OneLine: true, Body: []Stmt{&Return{&Call{Fun: l.expr(call.Args[0])}}}}}
	case "Object":
		return l.object(call.Args[0])
	case "JSMap":
		return l.expr(call.Args[0])
	case "As", "FromJS":
		return l.expr(call.Args[0])
	}
	return l.unsupported(call, "meta."+fn.Name())
}

// global returns the JavaScript global that x refers to by itself, as in
// document, if x is a property of globalThis.
func global(x Expr) Expr {
	if m, ok := x.(*Member); ok && !m.Optional {
		if g, ok := m.X.(*Global); ok && g.Name == "globalThis" {
			return &Global{m.Name}
		}
	}
	return x
}

// jsArg lowers a value that is passed to JavaScript. Go maps must be converted
// explicitly, because JavaScript code usually expects an object.
func (l *lower) jsArg(e ast.Expr) Expr {
	e = ast.Unparen(e)
	t := l.info.TypeOf(e)
	if lit, ok := e.(*ast.CompositeLit); ok {
		if s, ok := t.Underlying().(*types.Slice); ok && isAny(s.Elem()) {
			out := &Array{Layout: l.layout(lit.Lbrace, lit.Elts, lit.Rbrace)}
			for _, x := range lit.Elts {
				if _, ok := x.(*ast.KeyValueExpr); ok {
					return &JSArg{X: l.expr(e)}
				}
				out.Elems = append(out.Elems, l.jsArg(x))
			}
			return out
		}
	}
	if holdsMap(t) {
		l.errorf(e, "a Go map cannot be passed to JavaScript directly; use meta.Object for an object, or meta.JSMap for a Map")
		return &Undefined{}
	}
	if x := l.expr(e); !l.src.std && couldHoldMap(t) {
		return &JSArg{X: x}
	} else {
		return x
	}
}

// holdsMap reports whether t is a map, or a slice or array of them.
func holdsMap(t types.Type) bool {
	switch u := core(t).(type) {
	case *types.Map:
		return true
	case *types.Slice:
		return holdsMap(u.Elem())
	case *types.Array:
		return holdsMap(u.Elem())
	}
	return false
}

// couldHoldMap is like holdsMap, but for values whose type is only known when the
// program runs.
func couldHoldMap(t types.Type) bool {
	switch u := core(t).(type) {
	case nil:
		return typeParam(t) != nil
	case *types.Interface:
		return true
	case *types.Slice:
		return couldHoldMap(u.Elem())
	case *types.Array:
		return couldHoldMap(u.Elem())
	}
	return false
}

func isAny(t types.Type) bool {
	i, ok := t.Underlying().(*types.Interface)
	return ok && typeParam(t) == nil && i.Empty()
}

// object lowers the argument of meta.Object.
func (l *lower) object(e ast.Expr) Expr {
	e = ast.Unparen(e)
	elem := core(l.info.TypeOf(e)).(*types.Map).Elem()
	if holdsMap(elem) {
		l.errorf(e, "meta.Object does not convert maps inside a map; use a map[string]any with meta.Object or meta.JSMap for each value")
		return &Undefined{}
	}
	if lit, ok := e.(*ast.CompositeLit); ok {
		out := &Object{}
		for _, x := range lit.Elts {
			kv := x.(*ast.KeyValueExpr)
			key := l.info.Types[kv.Key].Value
			// In an object literal, __proto__ is not an ordinary property.
			if key == nil || constant.StringVal(key) == "__proto__" {
				out = nil
				break
			}
			var value Expr
			if v, ok := kv.Value.(*ast.CompositeLit); ok && v.Type == nil {
				value = l.composite(v, elem)
			} else if isInterface(elem) {
				value = l.jsArg(kv.Value)
			} else {
				value = l.store(kv.Value, elem)
			}
			out.Props = append(out.Props, Prop{Name: constant.StringVal(key), Value: value})
		}
		if out != nil {
			return out
		}
	}
	x := l.expr(e)
	if _, isLit := e.(*ast.CompositeLit); !isLit && !l.isNotNull(e) {
		x = &Binary{"??", x, &Array{}}
	}
	if couldHoldMap(elem) {
		x = &JSArg{X: x, Entries: true}
	}
	return &Call{Fun: &Member{X: &Global{"Object"}, Name: "fromEntries"}, Args: []Expr{x}}
}

// jsCall lowers a call to syscall/js.
func (l *lower) jsCall(call *ast.CallExpr, fn *types.Func, layout Layout) Expr {
	raw := func(from int) []Expr {
		var out []Expr
		for i, a := range call.Args[from:] {
			x := l.jsArg(a)
			if call.Ellipsis.IsValid() && from+i == len(call.Args)-1 {
				x = &Spread{x}
			}
			out = append(out, x)
		}
		return out
	}
	trim := func(n int) Layout {
		if len(layout.NL) <= n {
			return Layout{}
		}
		return Layout{NL: layout.NL[n:], Close: layout.Close}
	}
	if fn.Signature().Recv() == nil {
		switch fn.Name() {
		case "Global":
			return &Global{"globalThis"}
		case "ValueOf":
			return l.jsArg(call.Args[0])
		case "Null":
			return &Null{}
		case "Undefined":
			return &Undefined{}
		case "FuncOf":
			return l.jsFunc(call.Args[0])
		}
		return l.unsupported(call, "js."+fn.Name())
	}
	sel := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	x := global(l.expr(sel.X))
	if recv := recvNamed(fn); recv != nil && recv.Obj().Name() == "Func" {
		if fn.Name() == "Release" {
			return &Undefined{} // JavaScript frees functions itself
		}
	}
	name := func() (string, Expr) {
		if v := l.info.Types[call.Args[0]].Value; v != nil {
			return constant.StringVal(v), nil
		}
		return "", l.expr(call.Args[0])
	}
	member := func() Expr {
		if s, dynamic := name(); dynamic == nil {
			return &Member{X: x, Name: s}
		} else {
			return &Index{X: x, I: dynamic}
		}
	}
	switch fn.Name() {
	case "Get":
		return member()
	case "Set":
		l.emit(&Assign{Op: "=", Target: member(), X: raw(1)[0]})
		return nil
	case "Delete":
		return &Unary{"delete", member()}
	case "Index":
		return &Index{X: x, I: l.expr(call.Args[0])}
	case "SetIndex":
		l.emit(&Assign{Op: "=", Target: &Index{X: x, I: l.expr(call.Args[0])}, X: raw(1)[0]})
		return nil
	case "Length":
		return &Member{X: x, Name: "length"}
	case "Call":
		return &Call{Fun: global(member()), Args: raw(1), Layout: trim(1)}
	case "Invoke":
		return &Call{Fun: x, Args: raw(0), Layout: layout}
	case "New":
		return &NewExpr{Fun: x, Args: raw(0)}
	case "String", "Int", "Float", "Bool":
		return x
	case "IsNull":
		return &Binary{"===", x, &Null{}}
	case "IsUndefined":
		return &Binary{"===", l.expr(sel.X), &Undefined{}}
	case "IsNaN":
		return &Call{Fun: &Member{X: &Global{"Number"}, Name: "isNaN"}, Args: []Expr{x}}
	case "Truthy":
		return &Unary{"!", &Unary{"!", l.expr(sel.X)}}
	case "Equal":
		return &Binary{"===", x, l.expr(call.Args[0])}
	case "InstanceOf":
		return &Binary{"instanceof", x, global(l.expr(call.Args[0]))}
	}
	return l.unsupported(call, "js.Value."+fn.Name())
}

// jsFunc lowers the argument of js.FuncOf to a function with ordinary parameters.
func (l *lower) jsFunc(e ast.Expr) Expr {
	lit, ok := ast.Unparen(e).(*ast.FuncLit)
	if !ok {
		return l.unsupported(e, "js.FuncOf with something other than a function literal")
	}
	var names []*ast.Ident
	for _, f := range lit.Type.Params.List {
		names = append(names, f.Names...)
	}
	var args *types.Var
	if len(names) == 2 {
		if this, ok := l.info.Defs[names[0]].(*types.Var); ok && l.vars[this] != nil && len(l.vars[this].uses) > 0 {
			return l.unsupported(e, "using this in js.FuncOf")
		}
		args, _ = l.info.Defs[names[1]].(*types.Var)
	}
	ctx := &funcCtx{
		node: lit, name: "literal", facts: l.factsFor(l.src.path + ".lit$" + itoa(int(lit.Pos()))),
		sig: l.info.TypeOf(lit).(*types.Signature), params: map[*types.Var]int{}, jsArgs: &jsArgs{args: args},
	}
	// Find which arguments are used, and what the source calls them.
	alias := map[ast.Stmt]*types.Var{}
	argIndex := func(e ast.Expr) int {
		ix, ok := ast.Unparen(e).(*ast.IndexExpr)
		if !ok {
			return -1
		}
		id, ok := ast.Unparen(ix.X).(*ast.Ident)
		v := l.info.Types[ix.Index].Value
		if !ok || args == nil || l.info.ObjectOf(id) != args || v == nil {
			return -1
		}
		n, _ := constant.Int64Val(constant.ToInt(v))
		return int(n)
	}
	found := 0
	param := func(i int) *Local {
		for len(ctx.jsArgs.params) <= i {
			ctx.jsArgs.params = append(ctx.jsArgs.params, &Local{Name: "arg" + itoa(len(ctx.jsArgs.params))})
		}
		return ctx.jsArgs.params[i]
	}
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		if e, ok := n.(ast.Expr); ok {
			if i := argIndex(e); i >= 0 {
				param(i)
				found++
			}
		}
		return true
	})
	if args != nil && l.vars[args] != nil && len(l.vars[args].uses) != found {
		return l.unsupported(e, "using the arguments of js.FuncOf without a constant index")
	}
	for _, s := range lit.Body.List {
		a, ok := s.(*ast.AssignStmt)
		if !ok || a.Tok != token.DEFINE || len(a.Lhs) != 1 || len(a.Rhs) != 1 {
			continue
		}
		if i := argIndex(a.Rhs[0]); i >= 0 {
			v, _ := l.info.Defs[a.Lhs[0].(*ast.Ident)].(*types.Var)
			if v != nil && !l.vars[v].addrTaken {
				alias[s] = v
				local := l.declare(v)
				ctx.jsArgs.params[i] = local
			}
		}
	}

	outer, outerOut := l.fn, l.out
	ctx.parent = outer
	l.fn, l.out = ctx, nil
	list := slices.DeleteFunc(slices.Clone(lit.Body.List), func(s ast.Stmt) bool { return alias[s] != nil })
	if n := len(list); n > 0 {
		// The result is usually ignored, so return nil at the end is noise.
		if ret, ok := list[n-1].(*ast.ReturnStmt); ok && l.info.Types[ret.Results[0]].IsNil() {
			list = list[:n-1]
		}
	}
	l.functionBody(ctx, &ast.BlockStmt{Lbrace: lit.Body.Lbrace, List: list, Rbrace: lit.Body.Rbrace})
	f := &Func{Params: ctx.jsArgs.params, Body: l.out, OneLine: l.line(lit.Body.Lbrace) == l.line(lit.Body.Rbrace)}
	l.fn, l.out = outer, outerOut
	f.Async = ctx.facts.Async
	return f
}

// unmarshal lowers json.Unmarshal, which needs a decoder for the target's type.
func (l *lower) unmarshal(call *ast.CallExpr) Expr {
	u, ok := ast.Unparen(call.Args[1]).(*ast.UnaryExpr)
	var t types.Type
	var target Expr
	if ok && u.Op == token.AND {
		t, target = l.info.TypeOf(u.X), l.expr(u.X)
	} else if p, isPtr := deref(l.info.TypeOf(call.Args[1])); isPtr {
		t, target = p, l.deref(l.expr(call.Args[1]), p)
	}
	tp := typeParam(t)
	if tp != nil && ok && u.Op == token.AND {
		target = l.address(u.X)
	} else if tp != nil {
		target = l.expr(call.Args[1]) // T must be a struct, so this is the object
	}
	if t == nil || tp == nil && (l.structType(t) == nil || l.typeInfo(t).Sym == nil) {
		return l.unsupported(call, "json.Unmarshal into something other than a pointer to a named struct")
	}
	var text Expr
	if conv, ok := ast.Unparen(call.Args[0]).(*ast.CallExpr); ok && l.info.Types[conv.Fun].IsType() && isString(l.info.TypeOf(conv.Args[0])) {
		text = l.expr(conv.Args[0]) // []byte(s)
	} else {
		text = &Call{Fun: &Polyfill{"decodeUTF8"}, Args: []Expr{l.expr(call.Args[0])}}
	}
	if tp != nil {
		return &Call{Fun: &Polyfill{"unmarshal"}, Args: []Expr{text, target, l.hiddenLocal(tp, "json", "")}}
	}
	return &Call{Fun: &Polyfill{"unmarshal"}, Args: []Expr{text, target, l.fromJSON(t, call)}}
}
