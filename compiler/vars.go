package compiler

import (
	"go/ast"
	"go/token"
	"go/types"
)

// use is one appearance of a variable.
type use struct {
	pos, end token.Pos
	fn       ast.Node   // the innermost function around it
	loops    []ast.Node // loops around it, outermost first
}

// varInfo describes how a variable is used within its function. These rules
// decide when to box variables, copy structs, and push to slices. They look only
// at the syntax of one top-level function, so that their results are predictable.
type varInfo struct {
	decl      use
	assigns   int          // assignments after the declaration, except appends to itself
	fresh     int          // those of assigns that are a value nothing else refers to
	appended  bool         // assigned an append to itself
	zero      bool         // declared without a value
	addrTaken bool         // &v, or a pointer method called on v
	written   bool         // a field or element of v is assigned
	captured  bool         // used in a nested function
	stale     bool         // assigned something other than a new slice
	lit       *ast.FuncLit // the function it is assigned
	shares    []use
	returns   []use
	returnsBy map[*ast.ReturnStmt]int // how often each return statement uses v
	ranges    []use                   // loops that range over v
	uses      []use
}

// varInfos describes the variables of a package.
type varInfos map[*types.Var]*varInfo

// literal returns the function literal that e always is, or nil if that is not known.
func (vars varInfos) literal(info *types.Info, e ast.Expr) *ast.FuncLit {
	switch e := ast.Unparen(e).(type) {
	case *ast.FuncLit:
		return e
	case *ast.Ident:
		v, _ := info.Uses[e].(*types.Var)
		vi := vars[v]
		if vi == nil || vi.decl.fn == nil || vi.addrTaken || vi.assigns > 1 || vi.assigns == 1 && !vi.zero {
			return nil
		}
		return vi.lit
	}
	return nil
}

// varAnalysis finds how the variables of a package are used.
type varAnalysis struct {
	info  *types.Info
	vars  varInfos
	stack []ast.Node
	// noAddr holds &v expressions that do not let the address escape.
	noAddr map[ast.Expr]bool
}

func analyzeVars(info *types.Info, files []*ast.File) varInfos {
	a := &varAnalysis{info: info, vars: varInfos{}, noAddr: map[ast.Expr]bool{}}
	for _, f := range files {
		ast.Inspect(f, a.visit)
	}
	return a.vars
}

func (a *varAnalysis) get(v *types.Var) *varInfo {
	vi := a.vars[v]
	if vi == nil {
		vi = &varInfo{}
		a.vars[v] = vi
	}
	return vi
}

func (a *varAnalysis) here(n ast.Node) use {
	u := use{pos: n.Pos(), end: n.End()}
	for i, p := range a.stack {
		switch p := p.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			u.fn = p
		case *ast.ForStmt:
			u.loops = append(u.loops, p)
		case *ast.RangeStmt:
			// The range expression is evaluated once, before the loop.
			if i+1 < len(a.stack) && a.stack[i+1] == p.X || n == p.X {
				continue
			}
			u.loops = append(u.loops, p)
		}
	}
	return u
}

// rootVar returns the variable that e selects from without following a pointer,
// and whether e is the variable itself.
func rootVar(info *types.Info, e ast.Expr) (*types.Var, bool) {
	direct := true
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			v, _ := info.ObjectOf(x).(*types.Var)
			return v, direct
		case *ast.SelectorExpr:
			sel := info.Selections[x]
			if sel == nil {
				v, _ := info.ObjectOf(x.Sel).(*types.Var)
				return v, direct
			}
			if sel.Kind() != types.FieldVal || sel.Indirect() {
				return nil, false
			}
			e, direct = x.X, false
		case *ast.IndexExpr:
			t := info.TypeOf(x.X)
			if t == nil {
				return nil, false
			}
			if _, ok := t.Underlying().(*types.Array); !ok {
				return nil, false
			}
			e, direct = x.X, false
		default:
			return nil, false
		}
	}
}

func (a *varAnalysis) isBuiltin(e ast.Expr, name string) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	b, ok := a.info.Uses[id].(*types.Builtin)
	return ok && b.Name() == name
}

// selfAppend returns the variable if rhs appends to lhs itself: s = append(s, x).
func (a *varAnalysis) selfAppend(lhs, rhs ast.Expr) *types.Var {
	call, ok := ast.Unparen(rhs).(*ast.CallExpr)
	if !ok || !a.isBuiltin(call.Fun, "append") {
		return nil
	}
	l, direct := rootVar(a.info, lhs)
	if _, isIdent := ast.Unparen(lhs).(*ast.Ident); l == nil || !direct || !isIdent {
		return nil
	}
	if arg, ok := ast.Unparen(call.Args[0]).(*ast.Ident); ok && a.info.ObjectOf(arg) == l {
		return l
	}
	return nil
}

// assign records that v is given the value of rhs, which may be nil if unknown.
func (a *varAnalysis) assign(v *types.Var, rhs ast.Expr) {
	vi := a.get(v)
	if rhs == nil {
		vi.stale = true
		return
	}
	rhs = ast.Unparen(rhs)
	if lit, ok := rhs.(*ast.FuncLit); ok {
		vi.lit = lit
	}
	if _, isSlice := core(v.Type()).(*types.Slice); !isSlice {
		return
	}
	switch e := rhs.(type) {
	case *ast.CompositeLit:
		return
	case *ast.Ident:
		if a.info.Types[e].IsNil() {
			return
		}
	case *ast.CallExpr:
		if a.isBuiltin(e.Fun, "make") {
			return
		}
	}
	vi.stale = true
}

func (a *varAnalysis) visit(n ast.Node) bool {
	if n == nil {
		a.stack = a.stack[:len(a.stack)-1]
		return true
	}
	defer func() { a.stack = append(a.stack, n) }()
	switch n := n.(type) {
	case *ast.AssignStmt:
		for i, lhs := range n.Lhs {
			var rhs ast.Expr
			if len(n.Lhs) == len(n.Rhs) {
				rhs = n.Rhs[i]
			}
			v, direct := rootVar(a.info, lhs)
			if v == nil {
				continue
			}
			if !direct {
				a.get(v).written = true
				continue
			}
			if id, ok := ast.Unparen(lhs).(*ast.Ident); ok && a.info.Defs[id] != nil {
				a.get(v).decl = a.here(id)
			} else if a.selfAppend(lhs, firstOr(rhs, lhs)) == nil {
				a.get(v).assigns++
			} else {
				a.get(v).appended = true
			}
			if a.selfAppend(lhs, firstOr(rhs, lhs)) == nil {
				a.assign(v, rhs)
			}
		}
	case *ast.IncDecStmt:
		if v, direct := rootVar(a.info, n.X); v != nil {
			if direct {
				a.get(v).assigns++
			} else {
				a.get(v).written = true
			}
		}
	case *ast.ValueSpec:
		for i, name := range n.Names {
			if v, ok := a.info.Defs[name].(*types.Var); ok {
				a.get(v).decl = a.here(name)
				a.get(v).zero = len(n.Values) == 0
				if len(n.Values) == len(n.Names) {
					a.assign(v, n.Values[i])
				} else if len(n.Values) > 0 {
					a.assign(v, nil)
				}
			}
		}
	case *ast.RangeStmt:
		for _, e := range []ast.Expr{n.Key, n.Value} {
			if id, ok := e.(*ast.Ident); ok {
				if v, ok := a.info.Defs[id].(*types.Var); ok {
					a.stack = append(a.stack, n)
					a.get(v).decl = a.here(id)
					a.stack = a.stack[:len(a.stack)-1]
					a.assign(v, nil)
				} else if v, ok := a.info.Uses[id].(*types.Var); ok {
					a.get(v).assigns++
					a.assign(v, nil)
				}
			}
		}
		if v, _ := rootVar(a.info, n.X); v != nil {
			a.get(v).ranges = append(a.get(v).ranges, a.here(n))
		}
	case *ast.Field:
		for _, name := range n.Names {
			if v, ok := a.info.Defs[name].(*types.Var); ok {
				a.get(v).decl = a.here(name)
				a.get(v).stale = !a.isResult(n)
			}
		}
	case *ast.UnaryExpr:
		if n.Op == token.AND && !a.noAddr[n] {
			if v, _ := rootVar(a.info, n.X); v != nil {
				a.get(v).addrTaken = true
			}
		}
	case *ast.CallExpr:
		if fn := calledFunc(a.info, n); fn != nil && fn.Pkg() != nil && len(n.Args) > 0 {
			switch fn.Pkg().Path() + "." + fn.Name() {
			case metaPath + ".Push":
				a.noAddr[ast.Unparen(n.Args[0])] = true
			case jsonPath + ".Unmarshal", jsonPath + "/v2.Unmarshal":
				if x := asTarget(n); x != nil {
					a.noAddr[ast.Unparen(n.Args[1])] = true
					v, direct := rootVar(a.info, x)
					if v == nil {
						break
					}
					// Structs and arrays are changed. A nested function assigns others.
					a.get(v).written = true
					t := a.info.TypeOf(x)
					_, isStruct := t.Underlying().(*types.Struct)
					_, isArray := t.Underlying().(*types.Array)
					if direct && (!isStruct && !isArray || isTime(t)) {
						a.get(v).assigns++
						a.get(v).fresh++
						a.assign(v, nil)
					}
				}
			case "errors.As":
				// A nested function assigns the target. See errorsAs.
				if x := asTarget(n); x != nil {
					a.noAddr[ast.Unparen(n.Args[1])] = true
					if v, direct := rootVar(a.info, x); v != nil && direct {
						a.get(v).assigns++
						a.get(v).captured = true
						a.assign(v, nil)
					} else if v != nil {
						a.get(v).written = true
					}
				}
			}
		}
	case *ast.SelectorExpr:
		// Calling a pointer method on a value takes its address.
		if sel := a.info.Selections[n]; sel != nil && sel.Kind() == types.MethodVal {
			fn := sel.Obj().(*types.Func)
			_, ptrRecv := types.Unalias(fn.Signature().Recv().Type()).(*types.Pointer)
			if _, isPtr := types.Unalias(sel.Recv()).(*types.Pointer); ptrRecv && !isPtr && !sel.Indirect() {
				if v, _ := rootVar(a.info, n.X); v != nil {
					a.get(v).addrTaken = true
				}
			}
		}
	case *ast.Ident:
		a.ident(n)
	}
	return true
}

// isResult reports whether f, which is being visited, is a function result.
func (a *varAnalysis) isResult(f *ast.Field) bool {
	if len(a.stack) < 2 {
		return false
	}
	ft, ok := a.stack[len(a.stack)-2].(*ast.FuncType)
	return ok && ft.Results == a.stack[len(a.stack)-1]
}

func firstOr(a, b ast.Expr) ast.Expr {
	if a != nil {
		return a
	}
	return b
}

// ident records a use of a variable, and whether it could share its value.
func (a *varAnalysis) ident(id *ast.Ident) {
	v, ok := a.info.Uses[id].(*types.Var)
	if !ok || v.IsField() {
		return
	}
	vi := a.get(v)
	u := a.here(id)
	vi.uses = append(vi.uses, u)
	if vi.decl.pos.IsValid() && u.fn != vi.decl.fn {
		vi.captured = true
	}
	for _, n := range a.stack {
		if ret, ok := n.(*ast.ReturnStmt); ok {
			if vi.returnsBy == nil {
				vi.returnsBy = map[*ast.ReturnStmt]int{}
			}
			vi.returnsBy[ret]++
		}
	}
	parent := a.stack[len(a.stack)-1]
	switch p := parent.(type) {
	case *ast.IndexExpr:
		if p.X == id {
			return
		}
	case *ast.SliceExpr:
		if p.X == id {
			return // .slice() copies
		}
	case *ast.RangeStmt:
		if p.X == id {
			return
		}
	case *ast.BinaryExpr, *ast.IncDecStmt, *ast.SelectorExpr:
		return
	case *ast.UnaryExpr:
		if a.noAddr[p] {
			return
		}
	case *ast.AssignStmt:
		for _, lhs := range p.Lhs {
			if lhs == id {
				return
			}
		}
	case *ast.ReturnStmt:
		vi.returns = append(vi.returns, u)
		return
	case *ast.CallExpr:
		if a.isBuiltin(p.Fun, "len") || a.isBuiltin(p.Fun, "clear") || a.isBuiltin(p.Fun, "copy") {
			return
		}
		if a.isBuiltin(p.Fun, "append") && p.Args[0] == id {
			if as, ok := a.stack[len(a.stack)-2].(*ast.AssignStmt); ok && len(as.Lhs) == len(as.Rhs) {
				for i := range as.Rhs {
					if as.Rhs[i] == p && a.selfAppend(as.Lhs[i], p) != nil {
						return
					}
				}
			}
		}
	}
	vi.shares = append(vi.shares, u)
}

// canPush reports whether appending to v at an append can modify the array,
// because nothing else can refer to it yet.
func (vi *varInfo) canPush(at use) bool {
	if vi == nil || !vi.decl.pos.IsValid() || vi.decl.fn == nil || vi.stale || vi.addrTaken {
		return false
	}
	for _, loop := range vi.ranges {
		// A loop must not see the new elements. One in a nested function could
		// still be running, if it is async.
		if loop.pos <= at.pos && at.pos < loop.end || loop.fn != vi.decl.fn && loop.pos < at.pos {
			return false
		}
	}
	if at.fn != vi.decl.fn {
		return len(vi.shares) == 0 && len(vi.returns) == 0 && len(vi.ranges) == 0
	}
	for _, s := range vi.shares {
		if s.pos < at.end || commonLoop(s, at, vi.decl) {
			return false
		}
	}
	for _, r := range vi.returns {
		if r.fn != vi.decl.fn {
			return false
		}
	}
	return true
}

// commonLoop reports whether a and b are both in a loop that decl is outside of.
func commonLoop(a, b, decl use) bool {
	for _, l := range a.loops {
		if l.Pos() <= b.pos && b.pos < l.End() && !(l.Pos() <= decl.pos && decl.pos < l.End()) {
			return true
		}
	}
	return false
}

// onlyReturned reports whether pos is where a return statement returns v, which has no other
// use of v. Nothing can use it afterwards then, also if there is more code.
func (vi *varInfo) onlyReturned(pos token.Pos) bool {
	if vi.captured || vi.addrTaken || !vi.decl.pos.IsValid() {
		return false
	}
	for ret, uses := range vi.returnsBy {
		for _, x := range ret.Results {
			if id, ok := ast.Unparen(x).(*ast.Ident); ok && id.Pos() == pos {
				return uses == 1
			}
		}
	}
	return false
}

// lastUse reports whether v is not used after pos, so that its value can be
// moved instead of copied.
func (vi *varInfo) lastUse(pos token.Pos) bool {
	if vi == nil || vi.captured || vi.addrTaken || !vi.decl.pos.IsValid() {
		return false
	}
	var at *use
	for i := range vi.uses {
		if vi.uses[i].pos == pos {
			at = &vi.uses[i]
		}
	}
	if at == nil {
		return false
	}
	for _, u := range vi.uses {
		if u.pos > pos {
			return false
		}
	}
	return !commonLoop(*at, *at, vi.decl)
}

// calledFunc returns the named function or method that a call calls, or nil.
func calledFunc(info *types.Info, call *ast.CallExpr) *types.Func {
	switch f := withoutTypeArgs(info, call.Fun).(type) {
	case *ast.Ident:
		fn, _ := info.Uses[f].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		fn, _ := info.Uses[f.Sel].(*types.Func)
		return fn
	}
	return nil
}

// withoutTypeArgs returns f for f[int], if f is a generic function or method.
// Otherwise, it returns e without parentheses.
func withoutTypeArgs(info *types.Info, e ast.Expr) ast.Expr {
	e = ast.Unparen(e)
	x := e
	switch f := e.(type) {
	case *ast.IndexExpr:
		x = ast.Unparen(f.X)
	case *ast.IndexListExpr:
		x = ast.Unparen(f.X)
	}
	id, _ := x.(*ast.Ident)
	if sel, ok := x.(*ast.SelectorExpr); ok {
		id = sel.Sel
	}
	if _, ok := info.Uses[id].(*types.Func); ok {
		return x
	}
	return e
}
