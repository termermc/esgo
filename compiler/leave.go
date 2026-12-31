package compiler

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

// rangeLoop is a loop over an iterator function. Its body becomes a function
// that returns whether to continue, so break, continue, and return in it need
// another form.
type rangeLoop struct {
	// jumps holds the branch statements that leave the body.
	jumps map[*ast.BranchStmt]jump
	// exit is a variable that says how the body left the loop, if it did
	// something other than break. It is 0, or 1 + the index in exits.
	exit  *ir.Local
	exits []*ast.BranchStmt // nil for return
	ret   *ir.Local         // the results of a return
}

type jump int

const (
	jumpBreak    jump = iota // out of this loop
	jumpContinue             // to its next iteration
	jumpOut                  // to something around it
)

// realFn returns the function of the source that is being lowered, rather than
// the body of a loop in it.
func (l *lower) realFn() *funcCtx {
	ctx := l.fn
	for ctx.rangeLoop != nil {
		ctx = ctx.parent
	}
	return ctx
}

// findJumps finds the branch statements that leave a loop body.
func findJumps(body *ast.BlockStmt, label string) map[*ast.BranchStmt]jump {
	out := map[*ast.BranchStmt]jump{}
	inner := map[string]bool{}
	inspectFunc(body, func(n ast.Node) {
		if s, ok := n.(*ast.LabeledStmt); ok {
			inner[s.Label.Name] = true
		}
	})
	var visit func(n ast.Node, inLoop, inSwitch bool)
	visit = func(n ast.Node, inLoop, inSwitch bool) {
		ast.Inspect(n, func(m ast.Node) bool {
			if m == n {
				return true
			}
			switch m := m.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ForStmt, *ast.RangeStmt:
				visit(m, true, true)
				return false
			case *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
				visit(m, inLoop, true)
				return false
			case *ast.BranchStmt:
				kind := jumpBreak
				if m.Tok == token.CONTINUE {
					kind = jumpContinue
				}
				switch {
				case m.Tok != token.BREAK && m.Tok != token.CONTINUE:
				case m.Label != nil && inner[m.Label.Name]:
				case m.Label != nil && m.Label.Name != label:
					out[m] = jumpOut
				case m.Label != nil || m.Tok == token.CONTINUE && !inLoop || m.Tok == token.BREAK && !inSwitch:
					out[m] = kind
				}
			}
			return true
		})
	}
	visit(body, false, false)
	return out
}

// jumpOut leaves a loop over an iterator function for something around it.
func (l *lower) leaveLoop(s *ast.BranchStmt) {
	rl := l.fn.rangeLoop
	i := slices.Index(rl.exits, s)
	if i < 0 {
		i = len(rl.exits)
		rl.exits = append(rl.exits, s)
	}
	if rl.exit == nil {
		rl.exit = &ir.Local{Name: "$exit", Reassigned: true}
	}
	l.emit(&ir.Assign{Op: "=", Target: &ir.LocalRef{Local: rl.exit}, X: intLit(i + 1)})
	l.emit(&ir.Return{X: &ir.Lit{Text: "false"}})
}

// rangeFunc lowers a loop over an iterator function: f((k, v) => { ... }).
func (l *lower) rangeFunc(s *ast.RangeStmt, key, value *types.Var, label string) {
	rl := &rangeLoop{jumps: findJumps(s.Body, label)}
	outer, outerOut := l.fn, l.out
	l.fn = &funcCtx{
		parent: outer, node: outer.node, name: outer.name, sig: outer.sig, sync: outer.sync, params: map[*types.Var]int{},
		facts: l.factsFor(l.src.path + ".range$" + itoa(int(s.Pos()))), jsArgs: outer.jsArgs, state: outer.state, rangeLoop: rl,
	}
	l.out = nil
	f := &ir.Func{OneLine: l.line(s.Body.Lbrace) == l.line(s.Body.Rbrace)}
	for i, v := range []*types.Var{key, value} {
		switch {
		case v != nil:
			f.Params = append(f.Params, l.param(v))
		case i == 0 && value != nil:
			f.Params = append(f.Params, &ir.Local{Name: "_"})
		}
	}
	f.Body = append(l.out, l.loopBody(s)...)
	if n := len(s.Body.List); n == 0 || !terminates(s.Body) {
		f.Body = append(f.Body, &ir.Return{X: &ir.Lit{Text: "true"}})
	}
	l.fn, l.out = outer, outerOut

	if rl.exit != nil {
		l.emit(&ir.Declare{Locals: []*ir.Local{rl.exit}, Inits: []ir.Expr{intLit(0)}})
	}
	if rl.ret != nil {
		l.emit(&ir.Declare{Locals: []*ir.Local{rl.ret}, Inits: []ir.Expr{nil}})
	}
	// Call the iterator like any other function.
	yield := &ast.Ident{NamePos: s.X.End(), Name: "yield"}
	sig := core(l.info.TypeOf(s.X)).(*types.Signature)
	l.info.Types[yield] = types.TypeAndValue{Type: sig.Params().At(0).Type()}
	l.held[yield] = f
	call := &ast.CallExpr{Fun: s.X, Lparen: s.X.End(), Args: []ast.Expr{yield}, Rparen: s.X.End()}
	l.info.Types[call] = types.TypeAndValue{Type: types.NewTuple()}
	if x := l.callStmt(call); x != nil {
		l.emitCall(x)
	}
	for i, b := range rl.exits {
		at := l.out
		l.out = nil
		if b != nil {
			l.stmt(b, nil)
		} else {
			var x ir.Expr
			if rl.ret != nil {
				x = &ir.LocalRef{Local: rl.ret}
			}
			l.returnValue(x, false)
		}
		then := l.out
		l.out = at
		l.emit(&ir.If{Cond: &ir.Binary{Op: "===", X: &ir.LocalRef{Local: rl.exit}, Y: intLit(i + 1)}, Then: then})
	}
}

// nativeRange returns a loop with the same meaning as one over a standard
// iterator, if JavaScript can loop over its argument directly.
func (l *lower) nativeRange(s *ast.RangeStmt) *ast.RangeStmt {
	call, ok := ast.Unparen(s.X).(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return nil
	}
	fn := calledFunc(l.info, call)
	if fn == nil || fn.Pkg() == nil {
		return nil
	}
	blank := &ast.Ident{NamePos: s.X.Pos(), Name: "_"}
	out := *s
	out.X = call.Args[0]
	switch fn.Pkg().Path() + "." + fn.Name() {
	case "maps.All", "slices.All", "maps.Keys":
	case "maps.Values", "slices.Values":
		if s.Key != nil {
			out.Key, out.Value = blank, s.Key
		}
	default:
		list := listFuncs[fn.Pkg().Path()+"."+fn.Name()]
		if list == "" {
			return nil
		}
		out.X = l.listCall(call, fn, list)
		if s.Key != nil {
			out.Key, out.Value = blank, s.Key
		}
	}
	return &out
}

// listFuncs holds functions of esgo's standard library that return a slice with the
// values of an iterator.
var listFuncs = map[string]string{
	"strings.SplitSeq": "Split", "strings.SplitAfterSeq": "SplitAfter", "strings.FieldsSeq": "Fields",
	"strings.FieldsFuncSeq": "FieldsFunc", "strings.Lines": "lines", "slices.Chunk": "chunk",
}

// listCall returns a call of the function in listFuncs with the arguments of call.
func (l *lower) listCall(call *ast.CallExpr, fn *types.Func, name string) ast.Expr {
	id := &ast.Ident{NamePos: call.Pos(), Name: name}
	l.info.Uses[id] = l.sources[fn.Pkg().Path()].types.Scope().Lookup(name)
	// Its parameters and type parameters are the same.
	sig := l.info.TypeOf(call.Fun).(*types.Signature)
	yield := core(sig.Results().At(0).Type()).(*types.Signature).Params().At(0).Type().Underlying().(*types.Signature)
	result := types.NewSlice(yield.Params().At(0).Type())
	l.info.Types[id] = types.TypeAndValue{Type: types.NewSignatureType(nil, nil, nil, sig.Params(), types.NewTuple(types.NewVar(call.Pos(), nil, "", result)), false)}
	var from *ast.Ident
	switch f := withoutTypeArgs(l.info, call.Fun).(type) {
	case *ast.Ident:
		from = f
	case *ast.SelectorExpr:
		from = f.Sel
	}
	if in, ok := l.info.Instances[from]; ok {
		l.info.Instances[id] = in
	}
	out := *call
	out.Fun = id
	l.info.Types[&out] = types.TypeAndValue{Type: result}
	return &out
}

// returnValue leaves the current function with its results lowered to x, or nil
// if it has none, or they are already in the named results. last is set if
// nothing follows.
func (l *lower) returnValue(x ir.Expr, last bool) {
	if rl := l.fn.rangeLoop; rl != nil {
		if x != nil {
			if rl.ret == nil {
				rl.ret = &ir.Local{Name: "$ret", Reassigned: true}
			}
			l.emit(&ir.Assign{Op: "=", Target: &ir.LocalRef{Local: rl.ret}, X: x})
		}
		l.leaveLoop(nil)
		return
	}
	ctx := l.fn
	if ctx.defers == nil {
		if x == nil && len(ctx.results) > 0 {
			x = l.resultRefs(ctx)
		}
		l.emit(&ir.Return{X: x})
		return
	}
	switch {
	case x == nil:
	case ctx.defers.result != nil:
		l.emit(&ir.Assign{Op: "=", Target: &ir.LocalRef{Local: ctx.defers.result}, X: x})
	case len(ctx.results) == 1:
		l.setResult(ctx.results[0], x)
	case slices.ContainsFunc(ctx.results, l.pointedTo):
		d := &ir.Destructure{X: x}
		for range ctx.results {
			d.Locals = append(d.Locals, &ir.Local{Name: "$r"})
		}
		l.emit(d)
		for i, v := range ctx.results {
			l.setResult(v, &ir.LocalRef{Local: d.Locals[i]})
		}
	case len(ctx.results) > 1:
		a := &ir.AssignTuple{X: x}
		for _, v := range ctx.results {
			a.Targets = append(a.Targets, l.resultTarget(v))
		}
		l.emit(a)
	}
	if !last {
		// The deferred calls and the actual return come after the scope.
		ctx.defers.scope.Label = "$body"
		l.emit(&ir.Branch{Kind: "break", Label: "$body"})
	}
}

// selectStmt lowers a select statement.
func (l *lower) selectStmt(s *ast.SelectStmt) {
	if len(s.Body.List) == 0 {
		l.markAsync(s, "select")
		l.emit(&ir.ExprStmt{X: &ir.Await{X: &ir.NewExpr{Fun: &ir.Global{Name: "Promise"}, Args: []ir.Expr{&ir.Func{OneLine: true}}}}})
		return
	}
	index, value, has := &ir.Local{Name: "$i"}, &ir.Local{Name: "$v"}, &ir.Local{Name: "$ok"}
	ops := &ir.Array{}
	var fallback *ast.CommClause
	breaks, usesValue, usesHas := false, false, false
	type clause struct {
		*ast.CommClause
		lhs []ast.Expr
		tok token.Token
	}
	var clauses []clause
	recv := func(e ast.Expr) {
		ops.Elems = append(ops.Elems, &ir.Array{Elems: []ir.Expr{l.expr(ast.Unparen(e).(*ast.UnaryExpr).X)}})
	}
	for _, c := range s.Body.List {
		c := c.(*ast.CommClause)
		breaks = breaks || breaksOut(c.Body)
		out := clause{CommClause: c}
		switch comm := c.Comm.(type) {
		case nil:
			fallback = c
			continue
		case *ast.SendStmt:
			ch := core(l.info.TypeOf(comm.Chan)).(*types.Chan)
			ops.Elems = append(ops.Elems, &ir.Array{Elems: []ir.Expr{l.expr(comm.Chan), l.store(comm.Value, ch.Elem())}})
		case *ast.ExprStmt:
			recv(comm.X)
		case *ast.AssignStmt:
			recv(comm.Rhs[0])
			l.checkAsyncAssign(comm.Lhs, l.info.TypeOf(comm.Rhs[0]))
			out.lhs, out.tok = comm.Lhs, comm.Tok
			usesValue = usesValue || !isBlank(comm.Lhs[0])
			usesHas = usesHas || len(comm.Lhs) > 1 && !isBlank(comm.Lhs[1])
		}
		clauses = append(clauses, out)
	}
	d := &ir.Destructure{Locals: []*ir.Local{index, nil, nil}}
	if usesValue {
		d.Locals[1] = value
	}
	if usesHas {
		d.Locals[2] = has
	}
	if fallback != nil {
		d.X = &ir.Call{Fun: &ir.Polyfill{Name: "poll"}, Args: []ir.Expr{ops}}
	} else {
		l.markAsync(s, "select")
		d.X = &ir.Await{X: &ir.Call{Fun: &ir.Polyfill{Name: "select"}, Args: []ir.Expr{ops}}}
	}
	if len(clauses) > 0 {
		l.emit(d)
	}
	body := func(c clause) []ir.Stmt {
		outer := l.out
		l.out = nil
		for i, e := range c.lhs {
			if isBlank(e) {
				continue
			}
			x := &ir.LocalRef{Local: []*ir.Local{value, has}[i]}
			if v, ok := l.info.Defs[identOf(e)].(*types.Var); ok && c.tok == token.DEFINE {
				local := l.declare(v)
				l.sharedBox(local)
				l.emit(&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{l.boxed(local, x)}})
				continue
			}
			l.assignTo(e, x)
		}
		l.stmts(c.Body)
		out := l.out
		l.out = outer
		return out
	}
	if breaks {
		sw := &ir.Switch{Tag: &ir.LocalRef{Local: index}}
		for i, c := range clauses {
			sw.Cases = append(sw.Cases, &ir.Case{Values: []ir.Expr{intLit(i)}, Body: body(c)})
		}
		if fallback != nil {
			sw.Cases = append(sw.Cases, &ir.Case{Body: l.block(fallback.Body)})
		}
		l.emit(sw)
		return
	}
	// The last clause does not need a test.
	var rest []ir.Stmt
	if fallback != nil {
		rest = l.block(fallback.Body)
	}
	for i, c := range slices.Backward(clauses) {
		if b := body(c); rest == nil && i == len(clauses)-1 && fallback == nil {
			rest = append([]ir.Stmt{}, b...)
		} else {
			rest = []ir.Stmt{&ir.If{Cond: &ir.Binary{Op: "===", X: &ir.LocalRef{Local: index}, Y: intLit(i)}, Then: b, Else: rest}}
		}
	}
	if len(rest) == 1 {
		if _, isIf := rest[0].(*ir.If); isIf {
			l.emit(rest[0])
			return
		}
	}
	if len(rest) > 0 {
		l.emit(&ir.Block{Body: rest})
	}
}

func isBlank(e ast.Expr) bool {
	id := identOf(e)
	return id != nil && id.Name == "_"
}

func identOf(e ast.Expr) *ast.Ident {
	id, _ := ast.Unparen(e).(*ast.Ident)
	return id
}
