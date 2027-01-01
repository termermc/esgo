package compiler

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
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
func (l *lower) call(call *ast.CallExpr, stmt bool) ir.Expr {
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
		return l.awaitIf(&ir.Call{Fun: l.expr(fun), Args: args, Layout: layout}, async, call)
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
	id := withoutTypeArgs(l.info, fun)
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
			return l.awaitIf(&ir.Call{Fun: l.expr(fun), Args: l.args(call, sig, async, nil), Layout: layout}, async, call)
		}
		if typeParam(s.Recv()) == nil && !l.checkStd(call, fn) {
			return &ir.Undefined{}
		}
		if fn.Pkg() != nil && fn.Pkg().Path() == "time" && fn.Name() == "Stop" && !stmt {
			return l.unsupported(call, "using the result of Timer.Stop")
		}
		l.checkSubsliceArgs(call, fn, 0)
		facts := l.factsFor(funcKey(fn))
		args := l.args(call, sig, facts.Async, facts)
		l.contextKey(call, fn, args)
		return l.methodCall(call, l.recvExpr(sel, s, fn), s, fn, typeArgs(targs), args, layout)
	}

	if !l.checkStd(call, fn) {
		return &ir.Undefined{}
	}
	if x, ok := l.specialCall(call, fn); ok {
		return x
	}
	l.checkSubsliceArgs(call, fn, 0)
	facts := l.factsFor(funcKey(fn))
	args := l.args(call, sig, facts.Async, facts)
	l.contextKey(call, fn, args)
	if fn.Pkg().Path() == "cmp" && fn.Name() == "Or" {
		if x := orOperator(sig.Results().At(0).Type(), args); x != nil {
			return x
		}
	}
	if fn.Pkg().Path() == "math" && fn.Name() == "Pow" && len(args) == 2 { // not Pow(f())
		return &ir.Binary{Op: "**", X: args[0], Y: args[1]}
	}
	return l.staticCall(call, fn, args, typeArgs(targs), layout)
}

// specialCall handles standard functions that need compile-time information.
func (l *lower) specialCall(call *ast.CallExpr, fn *types.Func) (ir.Expr, bool) {
	switch fn.Pkg().Path() + "." + fn.Name() {
	case "strings.Split":
		sep, ok := l.constString(call.Args[1])
		if ok && sep == "" {
			return &ir.Array{Elems: []ir.Expr{&ir.Spread{X: l.expr(call.Args[0])}}}, true
		} else if ok {
			return callMember(l.expr(call.Args[0]), "split", l.expr(call.Args[1])), true
		}
	case "strings.Replace", "strings.ReplaceAll":
		n := int64(-1)
		if len(call.Args) == 4 {
			v := l.info.Types[call.Args[3]].Value
			if v == nil {
				break
			}
			n, _ = constant.Int64Val(constant.ToInt(v))
		}
		old, ok := l.constString(call.Args[1])
		if !ok || old == "" || n >= 0 && n != 1 {
			break
		}
		// JavaScript gives $ a special meaning in the new text.
		by, isConst := l.constString(call.Args[2])
		simple := isConst && !strings.Contains(by, "$")
		if !simple && n == 1 {
			break
		}
		x, from, to := l.expr(call.Args[0]), l.expr(call.Args[1]), l.expr(call.Args[2])
		switch {
		case !simple:
			return callMember(callMember(x, "split", from), "join", to), true
		case n == 1:
			return callMember(x, "replace", from, to), true
		}
		return callMember(x, "replaceAll", from, to), true
	case "slices.Replace":
		s, ok := core(l.info.TypeOf(call)).(*types.Slice)
		if !ok || l.copied(s.Elem()) || typeParam(s.Elem()) != nil || !l.stable(call.Args[1]) {
			break
		}
		l.checkSubsliceArgs(call, fn, 0)
		x, i, j := l.expr(call.Args[0]), l.expr(call.Args[1]), l.expr(call.Args[2])
		args := []ir.Expr{i, simplify(&ir.Binary{Op: "-", X: j, Y: l.expr(call.Args[1])}).(ir.Expr)}
		for k, a := range call.Args[3:] {
			if call.Ellipsis.IsValid() && k == len(call.Args)-4 {
				args = append(args, &ir.Spread{X: l.expr(a)})
			} else {
				args = append(args, l.store(a, s.Elem()))
			}
		}
		return callMember(x, "toSpliced", args...), true
	case "errors.AsType":
		if x := l.errorsAsType(call); x != nil {
			return x, true
		}
	case "errors.As":
		if !l.src.std { // it calls itself with a function
			return l.errorsAs(call, fn), true
		}
	case jsonPath + ".Unmarshal", jsonPath + "/v2.Unmarshal":
		return l.unmarshal(call, fn.Pkg().Path() == jsonPath), true
	case jsonPath + ".Marshal", jsonPath + "/v2.Marshal":
		if len(call.Args) != 1 {
			return l.unsupported(call, "json.Marshal with options"), true
		}
		x, v1 := call.Args[0], fn.Pkg().Path() == jsonPath
		name := "marshal"
		if v1 {
			name = "marshalV1"
		}
		return &ir.Call{Fun: &ir.Polyfill{Name: name}, Args: []ir.Expr{l.marshaled(x), l.encoder(l.info.TypeOf(x), v1, x)}}, true
	case "slices.Concat":
		s, ok := core(l.info.TypeOf(call)).(*types.Slice)
		if !ok || !l.copied(s.Elem()) || call.Ellipsis.IsValid() {
			break
		}
		out := &ir.Array{}
		for _, a := range call.Args {
			out.Elems = append(out.Elems, &ir.Spread{X: l.copyElems(l.expr(a), s.Elem())})
		}
		return out, true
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

// constString returns the value of a constant string.
func (l *lower) constString(e ast.Expr) (string, bool) {
	v := l.info.Types[e].Value
	if v == nil || v.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(v), true
}

func callMember(x ir.Expr, name string, args ...ir.Expr) ir.Expr {
	return &ir.Call{Fun: &ir.Member{X: x, Name: name}, Args: args}
}

// copyElems copies a slice of structs or arrays.
func (l *lower) copyElems(x ir.Expr, elem types.Type) ir.Expr {
	item := &ir.Local{Name: "x"}
	return &ir.Call{Fun: &ir.Member{X: x, Name: "map"}, Args: []ir.Expr{&ir.Func{
		Params: []*ir.Local{item}, OneLine: true, Body: []ir.Stmt{&ir.Return{X: &ir.Copy{X: &ir.LocalRef{Local: item}, Type: elem}}},
	}}}
}

// recvExpr lowers the receiver of a method call.
func (l *lower) recvExpr(sel *ast.SelectorExpr, s *types.Selection, fn *types.Func) ir.Expr {
	if len(s.Index()) == 1 && !isInterface(s.Recv()) && typeParam(s.Recv()) == nil {
		_, ptrRecv := deref(fn.Signature().Recv().Type())
		_, isPtr := deref(s.Recv())
		if ptrRecv && !isPtr {
			return l.address(sel.X)
		}
	}
	return l.base(sel.X)
}

// typeArgs returns the types in a list, which may be nil.
func typeArgs(list *types.TypeList) []types.Type {
	var out []types.Type
	for t := range list.Types() {
		out = append(out, t)
	}
	return out
}

// methodCall calls a method, given its receiver expression, its own type arguments,
// and lowered arguments.
func (l *lower) methodCall(n ast.Node, x ir.Expr, sel *types.Selection, fn *types.Func, targs []types.Type, args []ir.Expr, layout ir.Layout) ir.Expr {
	index := sel.Index()
	x, t := l.path(x, sel.Recv(), index[:len(index)-1])

	if tp := typeParam(t); tp != nil {
		l.calleeAsync = false
		return &ir.Call{Fun: l.hiddenLocal(tp, "method", fn.Name()), Args: append([]ir.Expr{x}, args...), Layout: shift(layout)}
	}
	if isInterface(t) {
		async := l.methodDirective(fn, "async")
		l.calleeAsync = async
		x := &ir.IfaceCall{X: x, Name: fn.Name(), Args: args, Layout: layout}
		if !async || l.noAwait {
			return x
		}
		l.markAsync(nodeOr(n, l.fn.node), fn.Name())
		return &ir.Await{X: x}
	}
	elem, isPtr := deref(t)
	if _, ptrRecv := deref(fn.Signature().Recv().Type()); !ptrRecv && isPtr {
		x = l.deref(x, elem)
	}
	if c, ok := x.(*ir.Copy); ok {
		x = c.X
	}
	// The type parameters of the receiver come first, as in lowerFuncDecl. A forwarder
	// is inside the generic type itself, which has no type arguments.
	if named := namedType(elem); named != nil {
		targs = append(typeArgs(named.TypeArgs()), targs...)
	}
	return l.staticCall(n, fn, append([]ir.Expr{x}, args...), targs, shift(layout))
}

func nodeOr(n, other ast.Node) ast.Node {
	if n != nil {
		return n
	}
	return other
}

// shift adds a receiver to the start of an argument layout.
func shift(l ir.Layout) ir.Layout {
	if len(l.NL) == 0 {
		return l
	}
	return ir.Layout{NL: append([]bool{false}, l.NL...), Close: l.Close}
}

// staticCall calls a known function. args includes the receiver, and targs its type
// arguments.
func (l *lower) staticCall(n ast.Node, fn *types.Func, args []ir.Expr, targs []types.Type, layout ir.Layout) ir.Expr {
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
	if facts.Inline != nil && !(l.noAwait && facts.Async) && l.canInline(fn, facts.Inline) {
		if x, ok := l.inlineCall(facts.Inline, args); ok {
			if facts.Async && n != nil {
				l.markAsync(n, displayName(l.src, fn))
			}
			return x
		}
	}
	x := &ir.Call{Fun: l.funcRef(fn), Args: args, Layout: layout}
	if !facts.Async || l.noAwait {
		return x
	}
	l.markAsync(nodeOr(n, l.fn.node), displayName(l.src, fn))
	return &ir.Await{X: x}
}

// hiddenArgs returns the hidden arguments for calling a generic function.
func (l *lower) hiddenArgs(n ast.Node, fn *types.Func, facts *funcFacts, targs []types.Type) []ir.Expr {
	if len(targs) == 0 {
		return nil
	}
	at := nodeOr(n, l.fn.node)
	sig := fn.Origin().Signature()
	tparams := slices.AppendSeq(slices.Collect(sig.RecvTypeParams().TypeParams()), sig.TypeParams().TypeParams())
	for i, t := range targs {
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
		if i < len(tparams) {
			l.checkReadonlyMethods(at, t, tparams[i].Constraint())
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
	var out []ir.Expr
	for _, h := range sortedHidden(facts.Hidden) {
		if h.param >= len(targs) {
			continue
		}
		t := targs[h.param]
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
		case "json", "jsonv1":
			out = append(out, l.decoder(t, h.kind == "jsonv1", true, at))
		case "encode", "encodev1":
			out = append(out, l.encoder(t, h.kind == "encodev1", at))
		case "method":
			out = append(out, l.methodArg(t, h.name, fn, h.param, at))
		}
	}
	return out
}

// classArg returns the class that a generic function uses to check for t.
func (l *lower) classArg(t types.Type, n ast.Node) ir.Expr {
	elem, _ := deref(t)
	if l.structType(elem) == nil || namedType(elem) == nil {
		return l.unsupported(n, "checking for "+l.typeName(t)+" in a generic function")
	}
	test, ok := l.typeTest(&ir.Null{}, t, n).(*ir.TypeTest)
	if !ok || test.Type == nil {
		return &ir.Undefined{}
	}
	return &ir.SymRef{Sym: test.Type.Sym}
}

// methodArg returns a function that calls a method of t.
func (l *lower) methodArg(t types.Type, name string, callee *types.Func, param int, n ast.Node) ir.Expr {
	obj, index, indirect := types.LookupFieldOrMethod(t, true, l.src.types, name)
	fn, ok := obj.(*types.Func)
	if !ok {
		return l.unsupported(n, "method "+name)
	}
	_ = indirect
	if !isInterface(t) && !l.checkStd(n, fn) {
		return &ir.Undefined{}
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
		return &ir.SymRef{Sym: l.funcSym(fn)}
	}
	recv := &ir.Local{Name: "x"}
	var sel *types.Selection
	for s := range types.NewMethodSet(t).Methods() {
		if s.Obj().Name() == name {
			sel = s
		}
	}
	if sel == nil {
		return l.unsupported(n, "method "+name)
	}
	f := l.wrapFunc(sel.Type().(*types.Signature), func(args []ir.Expr) ir.Expr {
		return l.methodCall(n, &ir.LocalRef{Local: recv}, sel, fn, nil, args, ir.Layout{})
	})
	f.Params = append([]*ir.Local{recv}, f.Params...)
	return f
}

// args lowers and converts the arguments of a call. Structs are not copied,
// because a function copies its parameters if it modifies them. The exception is
// the parameters in keeps, which a generic function keeps but cannot copy.
func (l *lower) args(call *ast.CallExpr, sig *types.Signature, async bool, facts *funcFacts) []ir.Expr {
	params := sig.Params()
	if len(call.Args) == 1 && params.Len() > 1 || len(call.Args) == 1 && isTuple(l.info.TypeOf(call.Args[0])) {
		if have, ok := l.info.TypeOf(call.Args[0]).(*types.Tuple); ok {
			for i := range have.Len() {
				pt := params.At(min(i, params.Len()-1)).Type()
				if sig.Variadic() && i >= params.Len()-1 {
					pt = pt.(*types.Slice).Elem()
				}
				l.checkAsyncMethods(call, have.At(i).Type(), pt)
				if isInterface(pt) && !isInterface(have.At(i).Type()) {
					l.unsupported(call, "passing several results that become interfaces")
				}
			}
			return []ir.Expr{&ir.Spread{X: l.expr(call.Args[0])}}
		}
	}
	var out []ir.Expr
	for i, arg := range call.Args {
		var t types.Type
		switch {
		case sig.Variadic() && i >= params.Len()-1 && call.Ellipsis.IsValid():
			out = append(out, &ir.Spread{X: l.expr(arg)})
			continue
		case sig.Variadic() && i >= params.Len()-1:
			t = params.At(params.Len() - 1).Type().(*types.Slice).Elem()
		default:
			t = params.At(i).Type()
		}
		from := l.info.TypeOf(arg)
		variadic := sig.Variadic() && i >= params.Len()-1
		if facts != nil && facts.Keeps[i] && !variadic {
			out = append(out, l.store(arg, t))
			continue
		}
		if facts != nil && facts.Tasks[i] {
			l.checkReadonlyFunc(arg, t)
			out = append(out, l.expr(arg)) // it can be async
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
	"slices.Delete": true, "slices.Insert": true, "slices.Replace": true,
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
		if lit := l.vars.literal(l.info, call.Fun); dynamic && lit != nil && l.fields.litBorrows(lit, i) {
			if l.factsFor(l.src.path + ".lit$" + itoa(int(lit.Pos()))).WritesParam[i] {
				l.errorf(arg, "this call writes to subslice%s; use slices.Clone", name)
			}
			continue
		}
		if fn != nil && fn.Signature().Recv() != nil {
			dynamic = isInterface(fn.Signature().Recv().Type())
		}
		if _, isSlice := core(l.info.TypeOf(arg)).(*types.Slice); dynamic && isSlice {
			l.errorf(arg, "cannot tell whether this call writes to subslice%s; use slices.Clone", name)
		}
	}
}

// inlineCall replaces a call with the body of a //js:inline function. It reports
// false if that could change what the program does, or if the body has a
// meta.OmitZero that depends on a struct which is not a literal here. Such a body is
// only small if most fields are known.
func (l *lower) inlineCall(body *inlineBody, args []ir.Expr) (ir.Expr, bool) {
	if split := splitRest(body, args); split != nil {
		if x, ok := l.inlineArgs(split, args, true); ok {
			return x, true
		}
	}
	if !body.rest && len(body.params) == len(args) {
		if split, args := splitLiterals(body, args); split != nil {
			if x, ok := l.inlineArgs(split, args, true); ok {
				return x, true
			}
		}
	}
	return l.inlineArgs(body, args, false)
}

// splitRest replaces a variadic parameter with one parameter for each argument of this
// call, if the body only spreads it, reads its length, or reads elements at constant
// indexes. It returns nil otherwise.
func splitRest(body *inlineBody, args []ir.Expr) *inlineBody {
	n := len(body.params) - 1
	if !body.rest || len(args) < n || slices.ContainsFunc(args, func(x ir.Expr) bool { _, ok := x.(*ir.Spread); return ok }) {
		return nil
	}
	rest := body.params[n]
	var locals []*ir.Local
	for range args[n:] {
		locals = append(locals, &ir.Local{Name: rest.Name})
	}
	isRest := func(x ir.Expr) bool {
		ref, ok := x.(*ir.LocalRef)
		return ok && ref.Local == rest
	}
	// spread reports whether x is rest..., which could be checked for Go maps.
	spread := func(x ir.Expr) (js, ok bool) {
		s, ok := x.(*ir.Spread)
		if !ok {
			return false, false
		}
		if arg, isJS := s.X.(*ir.JSArg); isJS && !arg.Entries {
			return true, isRest(arg.X)
		}
		return false, isRest(s.X)
	}
	// replace returns what to use instead of a read of the slice, or nil.
	replace := func(x any) ir.Expr {
		switch x := x.(type) {
		case *ir.Member:
			if x.Name == "length" && isRest(x.X) {
				return &ir.Lit{Text: strconv.Itoa(len(locals))}
			}
		case *ir.Index:
			if i, ok := number(x.I); ok && isRest(x.X) && i >= 0 && i < float64(len(locals)) && i == float64(int(i)) {
				return &ir.LocalRef{Local: locals[int(i)]}
			}
		}
		return nil
	}
	var root any = body.result
	if body.stmt != nil {
		root = body.stmt
	}
	known, ok := 0, true
	spreads := func(list []ir.Expr) {
		for _, x := range list {
			if _, ok := spread(x); ok {
				known++
			}
		}
	}
	ir.Walk(root, func(x any) bool {
		if replace(x) != nil {
			known++
		}
		switch x := x.(type) {
		case *ir.Call:
			spreads(x.Args)
		case *ir.NewExpr:
			spreads(x.Args)
		case *ir.IfaceCall:
			spreads(x.Args)
		case *ir.Array:
			spreads(x.Elems)
		case *ir.Assign:
			ok = ok && countLocal(x.Target, rest) == 0
		case *ir.Func, *ir.FieldPtr, *ir.ToPtr:
			// These could change an element, or read it later.
			ok = ok && countLocal(x, rest) == 0
		}
		return true
	})
	if !ok || known != countLocal(root, rest) {
		return nil
	}
	expand := func(list []ir.Expr, layout *ir.Layout) []ir.Expr {
		var out []ir.Expr
		for _, x := range list {
			if js, ok := spread(x); ok {
				if layout != nil {
					*layout = ir.Layout{} // it no longer matches
				}
				for _, local := range locals {
					var x ir.Expr = &ir.LocalRef{Local: local}
					if js {
						x = &ir.JSArg{X: x}
					}
					out = append(out, x)
				}
				continue
			}
			out = append(out, x)
		}
		return out
	}
	root = rewrite(ir.Clone(root, nil), func(x ir.Expr) ir.Expr {
		switch x := x.(type) {
		case *ir.Call:
			x.Args = expand(x.Args, &x.Layout)
		case *ir.NewExpr:
			x.Args = expand(x.Args, nil)
		case *ir.IfaceCall:
			x.Args = expand(x.Args, &x.Layout)
		case *ir.Array:
			x.Elems = expand(x.Elems, &x.Layout)
		}
		if y := replace(x); y != nil {
			return y
		}
		return x
	})
	out := &inlineBody{params: slices.Concat(body.params[:n], locals)}
	if body.stmt != nil {
		out.stmt = root.(ir.Stmt)
	} else {
		out.result = root.(ir.Expr)
	}
	return out
}

// splitLiterals replaces each parameter that is a struct literal at this call with one
// for each of its fields, if the body only reads those. It returns nil if there is none.
func splitLiterals(body *inlineBody, args []ir.Expr) (*inlineBody, []ir.Expr) {
	if e, ok := body.stmt.(*ir.ExprStmt); ok {
		body = &inlineBody{params: body.params, result: e.X}
	}
	if body.result == nil {
		return nil, nil // assignments need the struct itself
	}
	split := body
	for i := 0; i < len(split.params); i++ {
		lit, ok := args[i].(*ir.Construct)
		if !ok || lit.Type.Struct == nil || len(lit.Fields) != lit.Type.Struct.NumFields() {
			continue
		}
		p, reads, ok := split.params[i], 0, true
		fields := map[string]*ir.Local{}
		var locals []*ir.Local
		for f := range lit.Type.Struct.Fields() {
			local := &ir.Local{Name: f.Name()}
			fields[f.Name()] = local
			locals = append(locals, local)
		}
		ir.Walk(split.result, func(n any) bool {
			switch n := n.(type) {
			case *ir.Member:
				if ref, isRef := n.X.(*ir.LocalRef); isRef && ref.Local == p && fields[n.Name] != nil {
					reads++
				}
			case *ir.Func, *ir.FieldPtr:
				// These could change a field, or read it later.
				ok = ok && countLocal(n, p) == 0
			}
			return true
		})
		if !ok || reads != countLocal(split.result, p) {
			continue
		}
		result := rewrite(ir.Clone(split.result, nil), func(x ir.Expr) ir.Expr {
			if m, ok := x.(*ir.Member); ok {
				if ref, ok := m.X.(*ir.LocalRef); ok && ref.Local == p {
					return &ir.LocalRef{Local: fields[m.Name]}
				}
			}
			return x
		})
		split = &inlineBody{params: slices.Concat(split.params[:i], locals, split.params[i+1:]), result: result}
		args = slices.Concat(args[:i], lit.Fields, args[i+1:])
		i-- // the first field can be a literal too
	}
	if split == body {
		return nil, nil
	}
	return split, args
}

// omitsFields reports whether a meta.OmitZero in n depends on a field of p.
func omitsFields(n any, p *ir.Local) bool {
	found := false
	ir.Walk(n, func(n any) bool {
		if o, ok := n.(*ir.OmitZero); ok {
			ir.Walk(o.X, func(n any) bool {
				if m, ok := n.(*ir.Member); ok {
					ref, isRef := m.X.(*ir.LocalRef)
					found = found || isRef && ref.Local == p
				}
				return true
			})
		}
		return !found
	})
	return found
}

// foldObjects simplifies meta.Object and meta.OmitZero where the value is only known
// after inlining.
func (l *lower) foldObjects(n any) ir.Expr {
	return rewrite(n, func(x ir.Expr) ir.Expr {
		switch x := x.(type) {
		case *ir.Call:
			if m, ok := x.Fun.(*ir.Member); ok && m.Name == "fromEntries" && len(x.Args) == 1 {
				if g, ok := m.X.(*ir.Global); ok && g.Name == "Object" {
					if o := l.literalObject(x.Args[0]); o != nil {
						return o
					}
				}
			}
		case *ir.OmitZero:
			if zero, known := l.isZero(x); known && !zero {
				if !x.Map {
					return x.X
				}
				if o := l.literalObject(x.X); o != nil {
					return o
				}
			}
		case *ir.Object:
			x.Props = slices.DeleteFunc(x.Props, func(p ir.Prop) bool {
				o, ok := p.Value.(*ir.OmitZero)
				if !ok {
					return false
				}
				zero, _ := l.isZero(o)
				return zero
			})
		}
		return x
	})
}

// literalObject returns an object with the entries of x if it is a nil map or a map
// literal whose keys are constants, or else nil.
func (l *lower) literalObject(x ir.Expr) *ir.Object {
	arg, _ := x.(*ir.JSArg)
	if arg != nil {
		x = arg.X
	}
	if b, ok := x.(*ir.Binary); ok && b.Op == "??" {
		if _, isNull := b.X.(*ir.Null); isNull {
			return &ir.Object{}
		}
		x = b.X
	}
	m, ok := x.(*ir.NewExpr)
	if !ok {
		return nil
	}
	if g, ok := m.Fun.(*ir.Global); !ok || g.Name != "Map" || len(m.Args) > 1 {
		return nil
	}
	out := &ir.Object{}
	if len(m.Args) == 0 {
		return out
	}
	entries, ok := m.Args[0].(*ir.Array)
	if !ok {
		return nil
	}
	for _, e := range entries.Elems {
		pair, ok := e.(*ir.Array)
		if !ok || len(pair.Elems) != 2 {
			return nil
		}
		key := ""
		switch k := pair.Elems[0].(type) {
		case *ir.StrLit:
			key = k.Value
		case *ir.SymRef:
			v := l.constValue(k)
			if v == nil || v.Kind() != constant.String {
				return nil
			}
			key = constant.StringVal(v)
		default:
			return nil
		}
		if key == "__proto__" {
			return nil // not an ordinary property in an object literal
		}
		value := pair.Elems[1]
		if arg != nil && !isConstant(value) {
			value = &ir.JSArg{X: value}
		}
		out.Props = append(out.Props, ir.Prop{Name: key, Value: value})
	}
	return out
}

// constValue returns the value of a named constant, or nil if x is something else.
func (l *lower) constValue(x *ir.SymRef) constant.Value {
	s := l.sources[x.Sym.Pkg]
	if x.Sym.Kind != ir.SymConst || s == nil {
		return nil
	}
	c, ok := s.types.Scope().Lookup(x.Sym.Name).(*types.Const)
	if !ok {
		return nil
	}
	return c.Val()
}

// isZero reports whether the value of a meta.OmitZero is left out, if that is known.
func (l *lower) isZero(o *ir.OmitZero) (zero, known bool) {
	switch x := o.X.(type) {
	case *ir.Undefined:
		return true, true
	case *ir.Null:
		return !o.JS, true
	case *ir.StrLit:
		return !o.JS && x.Value == "", true
	case *ir.Lit:
		return !o.JS && (x.Text == "false" || x.Text == "0"), true
	case *ir.Object, *ir.Array, *ir.NewExpr, *ir.Func:
		return false, true
	case *ir.SymRef:
		v := l.constValue(x)
		if v == nil {
			return false, false
		}
		if o.JS {
			return false, true
		}
		switch v.Kind() {
		case constant.String:
			return constant.StringVal(v) == "", true
		case constant.Bool:
			return !constant.BoolVal(v), true
		case constant.Int:
			return constant.Sign(v) == 0, true
		}
	}
	return false, false
}

// inlineArgs replaces the parameters in a body. If strict is set, no argument may move
// past one that has an effect.
func (l *lower) inlineArgs(body *inlineBody, args []ir.Expr, strict bool) (ir.Expr, bool) {
	params := body.params
	if body.rest {
		n := len(params) - 1
		if len(args) == n+1 {
			if s, ok := args[n].(*ir.Spread); ok {
				args = append(slices.Clone(args[:n]), s.X)
			} else {
				args = append(slices.Clone(args[:n]), &ir.Array{Elems: args[n:]})
			}
		} else {
			args = append(slices.Clone(args[:n]), &ir.Array{Elems: slices.Clone(args[n:])})
		}
	}
	if len(params) != len(args) {
		return nil, false
	}
	var root any = body.result
	if body.stmt != nil {
		root = body.stmt
	}
	subst := map[*ir.Local]ir.Expr{}
	var order []int
	impure := 0
	for _, p := range params {
		if omitsFields(root, p) {
			return nil, false
		}
	}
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
			if _, isFunc := args[i].(*ir.Func); !isFunc && inNestedFunc(root, p) && !l.isConstLocal(args[i]) {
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
		ir.Walk(root, func(n any) bool {
			if ref, ok := n.(*ir.LocalRef); ok {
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
	if strict && impure > 0 {
		var seen []int
		ir.Walk(root, func(n any) bool {
			if ref, ok := n.(*ir.LocalRef); ok {
				if i := slices.Index(params, ref.Local); i >= 0 && !isConstant(args[i]) && !l.isConstLocal(args[i]) {
					seen = append(seen, i)
				}
			}
			return true
		})
		if !slices.IsSorted(seen) {
			return nil, false
		}
	}
	_ = order
	if body.stmt != nil {
		switch s := l.foldObjects(simplify(ir.Clone(body.stmt, subst))).(type) {
		case *ir.ExprStmt:
			return s.X, true
		default:
			l.lastInline = s
			return nil, true
		}
	}
	return l.foldObjects(simplify(ir.Clone(body.result, subst))), true
}

// isConstLocal reports whether x is a variable that is never reassigned.
func (l *lower) isConstLocal(x ir.Expr) bool {
	switch x := x.(type) {
	case *ir.LocalRef:
		v := l.varOf[x.Local]
		if v == nil {
			return !x.Local.Reassigned
		}
		vi := l.vars[v]
		return vi == nil || vi.assigns == 0 && !vi.addrTaken && !vi.appended
	case *ir.Global:
		return true
	}
	return false
}

func isConstant(x ir.Expr) bool {
	switch x.(type) {
	case *ir.Lit, *ir.StrLit, *ir.Null, *ir.Undefined, *ir.SymRef:
		return true
	}
	return false
}

func countLocal(n any, l *ir.Local) int {
	count := 0
	ir.Walk(n, func(n any) bool {
		if ref, ok := n.(*ir.LocalRef); ok && ref.Local == l {
			count++
		}
		return true
	})
	return count
}

func inNestedFunc(n any, l *ir.Local) bool {
	found := false
	ir.Walk(n, func(n any) bool {
		if f, ok := n.(*ir.Func); ok {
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
func isPure(x ir.Expr) bool { return isPureExcept(x, nil) }

// isHarmless is like isPure, but also allows map lookups and calls of a few common
// functions. They can be left out, but not moved or repeated.
func isHarmless(x ir.Expr) bool {
	return isPureExcept(x, func(c *ir.Call) bool {
		f, ok := c.Fun.(*ir.SymRef)
		return c.MapGet || ok && (f.Sym.Pkg == "errors" && f.Sym.Name == "New" || f.Sym.Pkg == "cmp" && f.Sym.Name == "Compare")
	})
}

func isPureExcept(x ir.Expr, allowed func(c *ir.Call) bool) bool {
	pure := true
	ir.Walk(x, func(n any) bool {
		switch n := n.(type) {
		case *ir.Call:
			pure = allowed != nil && allowed(n)
		case *ir.IfaceCall, *ir.Await, *ir.Dyn:
			pure = false
		case *ir.NewExpr:
			if g, ok := n.Fun.(*ir.Global); !ok || g.Name != "Map" && g.Name != "Array" {
				pure = false
			}
		case *ir.Func:
			return false
		}
		return pure
	})
	return pure
}

// orOperator returns a call of cmp.Or for type t as an operator, or nil if that would
// not be the same. An operator does not evaluate the values after the result.
func orOperator(t types.Type, args []ir.Expr) ir.Expr {
	if len(args) == 0 || typeParam(t) != nil {
		return nil
	}
	op := "??"
	switch u := t.Underlying().(type) {
	case *types.Basic:
		if u.Info()&(types.IsString|types.IsInteger|types.IsBoolean) == 0 {
			return nil // || skips NaN, which is not zero
		}
		op = "||"
	case *types.Pointer, *types.Interface, *types.Chan:
	default:
		return nil
	}
	out := args[0]
	for i, x := range args {
		if _, ok := x.(*ir.Spread); ok || i > 0 && !isHarmless(x) {
			return nil
		}
		if i > 0 {
			out = &ir.Binary{Op: op, X: out, Y: x}
		}
	}
	return out
}

// simplify tidies the result of inlining a function.
func simplify(n any) any {
	return rewrite(n, func(x ir.Expr) ir.Expr {
		switch x := x.(type) {
		case *ir.JSArg:
			switch x.X.(type) {
			case *ir.Lit, *ir.StrLit, *ir.Null, *ir.Undefined:
				return x.X // not a map
			}
		case *ir.Member:
			if c, ok := x.X.(*ir.Copy); ok {
				x.X = c.X
			}
		case *ir.Binary:
			a, okA := number(x.X)
			b, okB := number(x.Y)
			if okA && okB {
				switch x.Op {
				case "+":
					return &ir.Lit{Text: formatFloat(a + b)}
				case "-":
					return &ir.Lit{Text: formatFloat(a - b)}
				case "*":
					return &ir.Lit{Text: formatFloat(a * b)}
				case "/":
					if b != 0 {
						return &ir.Lit{Text: formatFloat(a / b)}
					}
				}
			}
			if okB && b == 0 && x.Op == "-" {
				return x.X
			}
		case *ir.Call:
			// A zero value for a hidden argument: (() => 0)().
			if f, ok := x.Fun.(*ir.Func); ok && f.OneLine && !f.Async && len(f.Params) == 0 && len(x.Args) == 0 && len(f.Body) == 1 {
				if ret, ok := f.Body[0].(*ir.Return); ok && ret.X != nil {
					return ret.X
				}
			}
			// slices.Clone(s[1:3]) is already a copy.
			if m, ok := x.Fun.(*ir.Member); ok && m.Name == "slice" && len(x.Args) == 0 {
				if inner, ok := m.X.(*ir.Call); ok {
					if im, ok := inner.Fun.(*ir.Member); ok && im.Name == "slice" {
						return inner
					}
				}
			}
		}
		return x
	})
}

func number(x ir.Expr) (float64, bool) {
	lit, ok := x.(*ir.Lit)
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(lit.Text, 64)
	return f, err == nil
}

// conversion lowers T(x).
func (l *lower) conversion(call *ast.CallExpr) ir.Expr {
	arg := call.Args[0]
	to, from := l.info.TypeOf(call), l.info.TypeOf(arg)
	if isInterface(to) {
		return l.store(arg, to)
	}
	for _, t := range []types.Type{to, from} {
		if b, ok := t.Underlying().(*types.Basic); ok && b.Kind() == types.UnsafePointer {
			l.errorf(call, "unsafe is not supported by esgo")
			return &ir.Undefined{}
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
			return &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "String"}, Name: "fromCodePoint"}, Args: []ir.Expr{x}}
		case isString(from):
			return x
		}
		if s, ok := uf.(*types.Slice); ok {
			if isByte(s.Elem()) {
				return &ir.Call{Fun: &ir.Polyfill{Name: "decodeUTF8"}, Args: []ir.Expr{x}}
			}
			return &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "String"}, Name: "fromCodePoint"}, Args: []ir.Expr{&ir.Spread{X: x}}}
		}
	}
	if s, ok := ut.(*types.Slice); ok && isString(from) {
		if isByte(s.Elem()) {
			return &ir.Call{Fun: &ir.Polyfill{Name: "encodeUTF8"}, Args: []ir.Expr{x}}
		}
		c := &ir.Local{Name: "c"}
		return &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Array"}, Name: "from"}, Args: []ir.Expr{x, &ir.Func{
			Params: []*ir.Local{c}, OneLine: true,
			Body: []ir.Stmt{&ir.Return{X: &ir.Call{Fun: &ir.Member{X: &ir.LocalRef{Local: c}, Name: "codePointAt"}, Args: []ir.Expr{&ir.Lit{Text: "0"}}}}},
		}}}
	}
	if isInteger(to) {
		return l.convertInt(arg, x, to, from)
	}
	if b, ok := ut.(*types.Basic); ok && b.Kind() == types.Float32 && !isInteger(from) {
		return &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Math"}, Name: "fround"}, Args: []ir.Expr{x}}
	}
	if l.changesStruct(call) {
		return l.convertStruct(x, to)
	}
	if _, ok := ut.(*types.Slice); ok {
		if _, ok := uf.(*types.Array); ok {
			return l.unsupported(call, "converting an array")
		}
	}
	return l.convert(arg, x, to)
}

// changesStruct reports whether call converts a struct to another struct type.
func (l *lower) changesStruct(call *ast.CallExpr) bool {
	if !l.info.Types[call.Fun].IsType() || len(call.Args) != 1 {
		return false
	}
	to, from := l.info.TypeOf(call), l.info.TypeOf(call.Args[0])
	return l.structType(to) != nil && l.structType(from) != nil && l.typeInfo(to) != l.typeInfo(from)
}

// convertStruct creates a struct of type t with the fields of x, whose type has the same ones.
// It could need another class, and the original could change later.
func (l *lower) convertStruct(x ir.Expr, t types.Type) ir.Expr {
	from := x
	var param *ir.Local
	if !isSimpleRef(x) {
		param = &ir.Local{Name: "x"}
		from = &ir.LocalRef{Local: param}
	}
	s := l.structType(t)
	c := &ir.Construct{Type: l.typeInfo(t), Fields: make([]ir.Expr, s.NumFields())}
	for i := range c.Fields {
		field := s.Field(i)
		c.Fields[i] = &ir.Member{X: from, Name: field.Name()}
		if l.copied(field.Type()) {
			c.Fields[i] = &ir.Copy{X: c.Fields[i], Type: field.Type()}
		}
	}
	if param == nil {
		return c
	}
	return &ir.Call{Fun: &ir.Func{Params: []*ir.Local{param}, OneLine: true, Body: []ir.Stmt{&ir.Return{X: c}}}, Args: []ir.Expr{x}}
}

// marshaled lowers the argument of json.Marshal. The encoder only reads the fields of a
// struct, so converting it to another type does not need a new one.
func (l *lower) marshaled(e ast.Expr) ir.Expr {
	for {
		call, ok := ast.Unparen(e).(*ast.CallExpr)
		if !ok || !l.changesStruct(call) {
			return l.expr(e)
		}
		e = call.Args[0]
	}
}

func isByte(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Kind() == types.Uint8
}

func (l *lower) builtin(call *ast.CallExpr, name string) ir.Expr {
	for _, a := range call.Args {
		if isTuple(l.info.TypeOf(a)) {
			return l.unsupported(call, "passing several results to "+name)
		}
	}
	arg := func(i int) ir.Expr { return l.expr(call.Args[i]) }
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
				return &ir.Member{X: x, Name: "size"}
			}
			return &ir.Binary{Op: "??", X: &ir.Member{X: x, Name: "size", Optional: true}, Y: &ir.Lit{Text: "0"}}
		}
		return &ir.Member{X: x, Name: "length"}
	case "cap":
		// Every slice is exactly as large as it needs to be.
		if _, ok := core(l.info.TypeOf(call.Args[0])).(*types.Chan); ok {
			return &ir.Member{X: arg(0), Name: "size"}
		}
		return &ir.Member{X: arg(0), Name: "length"}
	case "append":
		elems := l.appendArgs(call)
		base := arg(0)
		if a, ok := base.(*ir.Array); ok && len(a.Elems) == 0 {
			return &ir.Array{Elems: elems}
		}
		return &ir.Array{Elems: append([]ir.Expr{&ir.Spread{X: base}}, elems...)}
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
		args := make([]ir.Expr, len(call.Args))
		for i := range args {
			args[i] = arg(i)
		}
		return &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Math"}, Name: name}, Args: args}
	case "copy":
		if name, ok := l.subslice(call.Args[0]); ok {
			l.errorf(call, "copy writes to subslice%s; use slices.Clone", name)
		}
		if s, ok := core(l.info.TypeOf(call.Args[0])).(*types.Slice); ok && l.copied(s.Elem()) {
			return l.unsupported(call, "copy with structs")
		}
		if isString(l.info.TypeOf(call.Args[1])) {
			l.recordParamWrite(call.Args[0])
			bytes := &ir.Call{Fun: &ir.Polyfill{Name: "encodeUTF8"}, Args: []ir.Expr{arg(1)}}
			return &ir.Call{Fun: &ir.Polyfill{Name: "copySlice"}, Args: []ir.Expr{arg(0), bytes}}
		}
		l.recordParamWrite(call.Args[0])
		return &ir.Call{Fun: &ir.Polyfill{Name: "copySlice"}, Args: []ir.Expr{arg(0), arg(1)}}
	case "recover":
		if l.fn.state == nil {
			return l.unsupported(call, "recover outside a deferred function literal")
		}
		return &ir.Call{Fun: &ir.Member{X: &ir.LocalRef{Local: l.fn.state}, Name: "recover"}}
	}
	return l.unsupported(call, name)
}

// builtinStmt lowers a call to a builtin function as a statement.
func (l *lower) builtinStmt(call *ast.CallExpr, name string) ir.Expr {
	switch name {
	case "println", "print":
		if name == "print" {
			return l.unsupported(call, "print; use println")
		}
		args := make([]ir.Expr, len(call.Args))
		for i, a := range call.Args {
			args[i] = l.expr(a)
			if isTuple(l.info.TypeOf(a)) {
				args[i] = &ir.Spread{X: args[i]}
			}
			if s, ok := args[i].(*ir.StrLit); ok && i == 0 && len(call.Args) > 1 {
				// console.log treats % in its first argument as a format.
				args[i] = &ir.StrLit{Value: strings.ReplaceAll(s.Value, "%", "%%")}
			}
		}
		return &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "console"}, Name: "log"}, Args: args, Layout: l.layout(call.Lparen, call.Args, call.Rparen)}
	case "panic":
		l.emit(&ir.Panic{X: l.store(call.Args[0], types.NewInterfaceType(nil, nil))})
		return nil
	case "delete":
		if isTuple(l.info.TypeOf(call.Args[0])) {
			return l.unsupported(call, "passing several results to delete")
		}
		m := core(l.info.TypeOf(call.Args[0])).(*types.Map)
		if pkg := l.foreignVar(call.Args[0]); pkg != "" {
			l.errorf(call, "cannot modify variable of package %s", pkg)
		}
		return &ir.Call{Fun: &ir.Member{X: l.expr(call.Args[0]), Name: "delete", Optional: !l.isNotNull(call.Args[0])}, Args: []ir.Expr{l.value(call.Args[1], m.Key())}}
	case "clear":
		if pkg := l.foreignVar(call.Args[0]); pkg != "" {
			l.errorf(call, "cannot modify variable of package %s", pkg)
		}
		if s, ok := core(l.info.TypeOf(call.Args[0])).(*types.Slice); ok {
			if name, ok := l.subslice(call.Args[0]); ok {
				l.errorf(call, "clear writes to subslice%s; use slices.Clone", name)
			}
			l.recordParamWrite(call.Args[0])
			x := l.expr(call.Args[0])
			zero := l.zero(s.Elem(), call)
			switch zero.(type) {
			case *ir.Lit, *ir.StrLit, *ir.Null:
				return &ir.Call{Fun: &ir.Member{X: x, Name: "fill"}, Args: []ir.Expr{zero}}
			}
			if l.addressed(s.Elem()) {
				c, ok := zero.(*ir.Construct)
				if !ok {
					return l.unsupported(call, "clearing a slice whose elements have pointers to them")
				}
				// Clear each struct in place, so that pointers to it see the change.
				local := &ir.Local{Name: "x"}
				loop := &ir.ForOf{Locals: []*ir.Local{local}, X: x}
				for i, value := range c.Fields {
					if name := c.Type.Struct.Field(i).Name(); name != "_" {
						loop.Body = append(loop.Body, &ir.Assign{Op: "=", Target: &ir.Member{X: &ir.LocalRef{Local: local}, Name: name}, X: value})
					}
				}
				l.emit(loop)
				return nil
			}
			return &ir.Call{Fun: &ir.Polyfill{Name: "clearSlice"}, Args: []ir.Expr{x, l.zeroFunc(s.Elem(), call)}}
		}
		return &ir.Call{Fun: &ir.Member{X: l.expr(call.Args[0]), Name: "clear", Optional: !l.isNotNull(call.Args[0])}}
	case "close":
		return &ir.Call{Fun: &ir.Member{X: l.expr(call.Args[0]), Name: "close"}}
	}
	return l.builtin(call, name)
}

func (l *lower) appendArgs(call *ast.CallExpr) []ir.Expr {
	s, ok := core(l.info.TypeOf(call.Args[0])).(*types.Slice)
	if !ok {
		s, ok = core(l.info.TypeOf(call)).(*types.Slice)
	}
	if !ok {
		return []ir.Expr{l.unsupported(call, "this append")}
	}
	if call.Ellipsis.IsValid() {
		if isString(l.info.TypeOf(call.Args[1])) {
			return []ir.Expr{&ir.Spread{X: &ir.Call{Fun: &ir.Polyfill{Name: "encodeUTF8"}, Args: []ir.Expr{l.expr(call.Args[1])}}}}
		}
		if _, ok := core(l.info.TypeOf(call.Args[1])).(*types.Slice); !ok {
			return []ir.Expr{l.unsupported(call, "appending a type parameter")}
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
		return []ir.Expr{&ir.Spread{X: x}}
	}
	var out []ir.Expr
	for _, a := range call.Args[1:] {
		out = append(out, l.storedByte(a, l.store(a, s.Elem()), s.Elem()))
	}
	return out
}

func (l *lower) makeCall(call *ast.CallExpr) ir.Expr {
	t := l.info.TypeOf(call)
	switch u := core(t).(type) {
	case *types.Map:
		return &ir.NewExpr{Fun: &ir.Global{Name: "Map"}}
	case *types.Slice:
		if v := l.info.Types[call.Args[1]].Value; v != nil {
			if n, _ := constant.Int64Val(constant.ToInt(v)); n == 0 {
				return &ir.Array{}
			}
		}
		return l.filled(l.expr(call.Args[1]), u.Elem(), call)
	case *types.Chan:
		var size ir.Expr = &ir.Lit{Text: "0"}
		if len(call.Args) > 1 {
			size = l.expr(call.Args[1])
		}
		return &ir.NewExpr{Fun: &ir.Polyfill{Name: "Chan"}, Args: []ir.Expr{size, l.zeroFunc(u.Elem(), call)}}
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
	var elems []ir.Expr
	if call.Ellipsis.IsValid() {
		elems = []ir.Expr{&ir.Spread{X: l.expr(call.Args[1])}}
	} else {
		s := core(l.info.TypeOf(u.X)).(*types.Slice)
		for _, a := range call.Args[1:] {
			elems = append(elems, l.store(a, s.Elem()))
		}
	}
	l.emit(&ir.Append{Target: target, Slice: target, Elems: elems, Push: true})
}

// metaCall lowers a call to the meta package.
func (l *lower) metaCall(call *ast.CallExpr, fn *types.Func) ir.Expr {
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
	if isDyn(fn) {
		return l.dyn(call, fn)
	}
	switch fn.Name() {
	case "MustAwait":
		l.markAsync(call, "meta.MustAwait")
		return &ir.Await{X: l.expr(call.Args[0])}
	case "Await":
		l.markAsync(call, "meta.Await")
		return &ir.Await{X: &ir.Call{Fun: &ir.Polyfill{Name: "tryAwait"}, Args: []ir.Expr{l.expr(call.Args[0]), l.zeroFunc(targs.At(0), call)}}}
	case "Async":
		if lit, ok := ast.Unparen(call.Args[0]).(*ast.FuncLit); ok {
			f := l.funcLit(lit, false)
			f.Async = true
			return &ir.Call{Fun: f}
		}
		return &ir.Call{Fun: &ir.Func{Async: true, OneLine: true, Body: []ir.Stmt{&ir.Return{X: &ir.Call{Fun: l.expr(call.Args[0])}}}}}
	case "Import":
		l.errorf(call, "meta.Import can only be the value of a package variable")
		return &ir.Undefined{}
	case "Object":
		return l.object(call.Args[0])
	case "JSMap":
		return l.expr(call.Args[0])
	case "OmitZero":
		t := l.info.TypeOf(call.Args[0])
		o := &ir.OmitZero{JS: l.isJSValue(t)}
		ok := o.JS
		if typeParam(t) == nil && !ok {
			switch u := t.Underlying().(type) {
			case *types.Basic:
				ok = u.Info()&(types.IsString|types.IsBoolean|types.IsInteger) != 0
			case *types.Map:
				o.Map = true
				ok = isString(u.Key()) && !holdsMap(u.Elem()) && !couldHoldMap(u.Elem())
			}
		}
		if !ok {
			l.errorf(call, "meta.OmitZero does not support type %s", l.typeName(t))
			return &ir.Undefined{}
		}
		o.X = l.expr(call.Args[0])
		return l.foldObjects(o)
	case "As", "FromJS":
		return l.expr(call.Args[0])
	}
	return l.unsupported(call, "meta."+fn.Name())
}

// global returns the JavaScript global that x refers to by itself, as in
// document, if x is a property of globalThis.
func global(x ir.Expr) ir.Expr {
	if m, ok := x.(*ir.Member); ok && !m.Optional {
		if g, ok := m.X.(*ir.Global); ok && g.Name == "globalThis" {
			return &ir.Global{Name: m.Name}
		}
	}
	return x
}

// jsArg lowers a value that is passed to JavaScript. Go maps must be converted
// explicitly, because JavaScript code usually expects an object.
func (l *lower) jsArg(e ast.Expr) ir.Expr {
	e = ast.Unparen(e)
	t := l.info.TypeOf(e)
	if lit, ok := e.(*ast.CompositeLit); ok {
		if s, ok := t.Underlying().(*types.Slice); ok && isAny(s.Elem()) {
			out := &ir.Array{Layout: l.layout(lit.Lbrace, lit.Elts, lit.Rbrace)}
			for _, x := range lit.Elts {
				if _, ok := x.(*ast.KeyValueExpr); ok {
					return &ir.JSArg{X: l.expr(e)}
				}
				out.Elems = append(out.Elems, l.jsArg(x))
			}
			return out
		}
	}
	if holdsMap(t) {
		l.errorf(e, "a Go map cannot be passed to JavaScript directly; use meta.Object for an object, or meta.JSMap for a Map")
		return &ir.Undefined{}
	}
	if x := l.expr(e); !l.src.std && couldHoldMap(t) {
		return &ir.JSArg{X: x}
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
func (l *lower) object(e ast.Expr) ir.Expr {
	e = ast.Unparen(e)
	elem := core(l.info.TypeOf(e)).(*types.Map).Elem()
	if holdsMap(elem) {
		l.errorf(e, "meta.Object does not convert maps inside a map; use a map[string]any with meta.Object or meta.JSMap for each value")
		return &ir.Undefined{}
	}
	if lit, ok := e.(*ast.CompositeLit); ok {
		out := &ir.Object{}
		for _, x := range lit.Elts {
			kv := x.(*ast.KeyValueExpr)
			key := l.info.Types[kv.Key].Value
			// In an object literal, __proto__ is not an ordinary property.
			if key == nil || constant.StringVal(key) == "__proto__" {
				out = nil
				break
			}
			var value ir.Expr
			if v, ok := kv.Value.(*ast.CompositeLit); ok && v.Type == nil {
				value = l.composite(v, elem)
			} else if isInterface(elem) {
				value = l.jsArg(kv.Value)
			} else {
				value = l.store(kv.Value, elem)
			}
			out.Props = append(out.Props, ir.Prop{Name: constant.StringVal(key), Value: value})
		}
		if out != nil {
			return l.foldObjects(out)
		}
	}
	x := l.expr(e)
	if _, isLit := e.(*ast.CompositeLit); !isLit && !l.isNotNull(e) {
		x = &ir.Binary{Op: "??", X: x, Y: &ir.Array{}}
	}
	if couldHoldMap(elem) {
		x = &ir.JSArg{X: x, Entries: true}
	}
	return &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Object"}, Name: "fromEntries"}, Args: []ir.Expr{x}}
}

// jsCall lowers a call to syscall/js.
func (l *lower) jsCall(call *ast.CallExpr, fn *types.Func, layout ir.Layout) ir.Expr {
	raw := func(from int) []ir.Expr {
		var out []ir.Expr
		for i, a := range call.Args[from:] {
			x := l.jsArg(a)
			if call.Ellipsis.IsValid() && from+i == len(call.Args)-1 {
				x = &ir.Spread{X: x}
			}
			out = append(out, x)
		}
		return out
	}
	trim := func(n int) ir.Layout {
		if len(layout.NL) <= n {
			return ir.Layout{}
		}
		return ir.Layout{NL: layout.NL[n:], Close: layout.Close}
	}
	if fn.Signature().Recv() == nil {
		switch fn.Name() {
		case "Global":
			return &ir.Global{Name: "globalThis"}
		case "ValueOf":
			return l.jsArg(call.Args[0])
		case "Null":
			return &ir.Null{}
		case "Undefined":
			return &ir.Undefined{}
		case "FuncOf":
			return l.jsFunc(call.Args[0])
		}
		return l.unsupported(call, "js."+fn.Name())
	}
	sel := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	x := global(l.expr(sel.X))
	if recv := recvNamed(fn); recv != nil && recv.Obj().Name() == "Func" {
		if fn.Name() == "Release" {
			return &ir.Undefined{} // JavaScript frees functions itself
		}
	}
	name := func() (string, ir.Expr) {
		if v := l.info.Types[call.Args[0]].Value; v != nil {
			return constant.StringVal(v), nil
		}
		return "", l.expr(call.Args[0])
	}
	member := func() ir.Expr {
		if s, dynamic := name(); dynamic == nil {
			return &ir.Member{X: x, Name: s}
		} else {
			return &ir.Index{X: x, I: dynamic}
		}
	}
	switch fn.Name() {
	case "Get":
		return member()
	case "Set":
		l.emit(&ir.Assign{Op: "=", Target: member(), X: raw(1)[0]})
		return nil
	case "Delete":
		return &ir.Unary{Op: "delete", X: member()}
	case "Index":
		return &ir.Index{X: x, I: l.expr(call.Args[0])}
	case "SetIndex":
		l.emit(&ir.Assign{Op: "=", Target: &ir.Index{X: x, I: l.expr(call.Args[0])}, X: raw(1)[0]})
		return nil
	case "Length":
		return &ir.Member{X: x, Name: "length"}
	case "Call":
		return &ir.Call{Fun: global(member()), Args: raw(1), Layout: trim(1)}
	case "Invoke":
		return &ir.Call{Fun: x, Args: raw(0), Layout: layout}
	case "New":
		return &ir.NewExpr{Fun: x, Args: raw(0)}
	case "String", "Float", "Bool":
		return x
	case "Int": // it can be an index, and one such as "__proto__" would be dangerous
		return &ir.Call{Fun: &ir.Polyfill{Name: "valueInt"}, Args: []ir.Expr{x}}
	case "IsNull":
		return &ir.Binary{Op: "===", X: x, Y: &ir.Null{}}
	case "IsUndefined":
		return &ir.Binary{Op: "===", X: l.expr(sel.X), Y: &ir.Undefined{}}
	case "IsNaN":
		return &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Number"}, Name: "isNaN"}, Args: []ir.Expr{x}}
	case "Truthy":
		return &ir.Unary{Op: "!", X: &ir.Unary{Op: "!", X: l.expr(sel.X)}}
	case "Equal":
		return &ir.Binary{Op: "===", X: x, Y: l.expr(call.Args[0])}
	case "InstanceOf":
		return &ir.Binary{Op: "instanceof", X: x, Y: global(l.expr(call.Args[0]))}
	}
	return l.unsupported(call, "js.Value."+fn.Name())
}

// jsFunc lowers the argument of js.FuncOf to a function with ordinary parameters.
func (l *lower) jsFunc(e ast.Expr) ir.Expr {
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
	param := func(i int) *ir.Local {
		for len(ctx.jsArgs.params) <= i {
			ctx.jsArgs.params = append(ctx.jsArgs.params, &ir.Local{Name: "arg" + itoa(len(ctx.jsArgs.params))})
		}
		return ctx.jsArgs.params[i]
	}
	named := map[int]bool{} // arguments that cannot get the name of a variable, or have one
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		if a, ok := n.(*ast.AssignStmt); ok {
			for _, x := range a.Lhs {
				named[argIndex(x)] = true
			}
		}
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
		if i := argIndex(a.Rhs[0]); i >= 0 && !named[i] {
			// The variable can be the parameter if both always have the same value.
			v, _ := l.info.Defs[a.Lhs[0].(*ast.Ident)].(*types.Var)
			if v != nil && !l.vars[v].addrTaken && l.vars[v].assigns == 0 {
				named[i] = true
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
	f := &ir.Func{Params: ctx.jsArgs.params, Body: l.out, OneLine: l.line(lit.Body.Lbrace) == l.line(lit.Body.Rbrace)}
	l.fn, l.out = outer, outerOut
	f.Async = ctx.facts.Async
	return f
}

// asTarget returns x for errors.As(err, &x), or nil for other targets.
func asTarget(call *ast.CallExpr) ast.Expr {
	if len(call.Args) == 2 {
		if u, ok := ast.Unparen(call.Args[1]).(*ast.UnaryExpr); ok && u.Op == token.AND {
			return u.X
		}
	}
	return nil
}

// errorsAs lowers errors.As, whose target can be a pointer to any type. esgo's version
// gets two functions instead: one checks the type of an error, and one sets the target.
func (l *lower) errorsAs(call *ast.CallExpr, fn *types.Func) ir.Expr {
	if len(call.Args) != 2 {
		return l.unsupported(call, "passing several results to errors.As")
	}
	t, isPtr := deref(l.info.TypeOf(call.Args[1]))
	if !isPtr {
		return l.unsupported(call.Args[1], "errors.As with a target that is not a pointer")
	}
	checked, e := &ir.Local{Name: "e"}, &ir.Local{Name: "e"}
	test := l.typeTest(&ir.LocalRef{Local: checked}, t, call.Args[1])
	value := l.unwrap(&ir.LocalRef{Local: e}, t)
	if tp := typeParam(t); tp != nil {
		if facts, i := l.tparamIndex(tp); facts != nil {
			l.setInt(facts.Stores, i)
		}
	} else if l.copied(t) {
		value = &ir.Copy{X: value, Type: t}
	}
	outer := l.out
	l.out = nil
	if x := asTarget(call); x != nil {
		l.assignTo(x, value)
	} else if ptr := l.expr(call.Args[1]); typeParam(t) != nil {
		l.emit(&ir.SetPtr{Ptr: ptr, X: value, Boxed: l.boxFlag(t)})
	} else if l.structType(t) != nil {
		l.emit(&ir.Replace{Target: ptr, X: value})
	} else {
		l.emit(&ir.Assign{Op: "=", Target: l.deref(ptr, t), X: value})
	}
	set := l.out
	l.out = outer
	for _, s := range set {
		// The target is evaluated for each error that matches, instead of once before.
		pure := true
		ir.Walk(s, func(n any) bool {
			if x, ok := n.(ir.Expr); ok {
				pure = pure && isPure(x)
			}
			return pure
		})
		if !pure {
			return l.unsupported(call.Args[1], "errors.As with a target that calls a function; use a variable")
		}
	}
	return &ir.Call{Fun: l.funcRef(fn), Args: []ir.Expr{
		l.convert(call.Args[0], l.expr(call.Args[0]), fn.Signature().Params().At(0).Type()),
		&ir.Func{Params: []*ir.Local{checked}, Body: []ir.Stmt{&ir.Return{X: test}}, OneLine: true},
		&ir.Func{Params: []*ir.Local{e}, Body: set, OneLine: true},
	}}
}

// errorsAsType lowers errors.AsType for types that its generic code cannot check for or
// copy. It returns nil for others, which are pointers to structs and type parameters.
func (l *lower) errorsAsType(call *ast.CallExpr) ir.Expr {
	results, ok := l.info.TypeOf(call).(*types.Tuple)
	if !ok {
		return nil
	}
	t := results.At(0).Type()
	if _, isPtr := deref(t); isPtr || typeParam(t) != nil {
		return nil
	}
	checked, e := &ir.Local{Name: "e"}, &ir.Local{Name: "e"}
	test := l.typeTest(&ir.LocalRef{Local: checked}, t, call)
	value := l.unwrap(&ir.LocalRef{Local: e}, t)
	if l.copied(t) {
		value = &ir.Copy{X: value, Type: t}
	}
	as := l.sources["errors"].types.Scope().Lookup("asType").(*types.Func)
	return &ir.Call{Fun: l.funcRef(as), Args: []ir.Expr{
		l.convert(call.Args[0], l.expr(call.Args[0]), types.Universe.Lookup("error").Type()),
		&ir.Func{Params: []*ir.Local{checked}, Body: []ir.Stmt{&ir.Return{X: test}}, OneLine: true},
		&ir.Func{Params: []*ir.Local{e}, Body: []ir.Stmt{&ir.Return{X: value}}, OneLine: true},
		l.zero(t, call),
	}}
}

// unmarshal lowers json.Unmarshal, which needs a decoder for the target's type. Structs and
// arrays are changed, and other targets are assigned.
func (l *lower) unmarshal(call *ast.CallExpr, v1 bool) ir.Expr {
	if len(call.Args) != 2 {
		return l.unsupported(call, "json.Unmarshal with options, or with the results of another call")
	}
	t, isPtr := deref(l.info.TypeOf(call.Args[1]))
	if !isPtr {
		return l.unsupported(call, "json.Unmarshal into something other than a pointer")
	}
	var text ir.Expr
	if conv, ok := ast.Unparen(call.Args[0]).(*ast.CallExpr); ok && l.info.Types[conv.Fun].IsType() && isString(l.info.TypeOf(conv.Args[0])) {
		text = l.expr(conv.Args[0]) // []byte(s)
	} else {
		text = &ir.Call{Fun: &ir.Polyfill{Name: "decodeUTF8"}, Args: []ir.Expr{l.expr(call.Args[0])}}
	}
	x := asTarget(call)
	if x != nil {
		l.checkWrite(x)
	}
	result := func(f ir.Expr, target ...ir.Expr) ir.Expr {
		return &ir.Call{Fun: &ir.Polyfill{Name: "unmarshal"}, Args: append([]ir.Expr{text, f}, target...)}
	}
	if l.structType(t) != nil {
		if x != nil {
			target := l.expr(x)
			return result(l.decoder(t, v1, false, call), target)
		}
		target := l.expr(call.Args[1])
		return result(l.decoder(t, v1, false, call), target)
	}

	root := &ir.Codec{V1: v1}
	defer l.reportCodec(root, false, call)
	p, v := &ir.Local{Name: "p"}, &ir.Local{Name: "v"}
	ptr, value := &ir.LocalRef{Local: p}, &ir.LocalRef{Local: v}
	var target []ir.Expr
	params := []*ir.Local{v}
	outer := l.out
	l.out = nil
	switch _, isArray := t.Underlying().(*types.Array); {
	case x != nil && !isArray && l.repeatable(x):
		l.assignTo(x, l.decode(root, &oldValue{l.expr(x), false}, value, t, call))
	default:
		params = append(params, p)
		if x != nil {
			target = append(target, l.address(x))
		} else {
			target = append(target, l.expr(call.Args[1]))
		}
		decoded := l.decode(root, &oldValue{l.deref(ptr, t), false}, value, t, call)
		if l.anyPointer(t) {
			l.emit(&ir.SetPtr{Ptr: ptr, X: decoded, Boxed: l.boxFlag(t)})
		} else if isArray {
			l.emit(&ir.Replace{Target: ptr, X: decoded})
		} else {
			l.emit(&ir.Assign{Op: "=", Target: l.deref(ptr, t), X: decoded})
		}
	}
	set := l.out
	l.out = outer
	return result(&ir.Func{Params: params, Body: set, OneLine: true}, target...)
}
