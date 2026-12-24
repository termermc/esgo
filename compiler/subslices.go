package compiler

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// partValue says where a value could hold a subslice: a slice that shares its
// elements with another one in Go, but not in JavaScript. Bit n of at stands for
// n levels of elements, so that 1 is the value itself, and 2 its elements.
// Pointers do not count as a level.
type partValue struct {
	at uint8
	// Bits for the parameters of the function: the value could be a subslice of
	// one, or the parameter itself.
	of, same uint32
	pos      token.Pos // where the subslice comes from
}

// receiverBit stands for the receiver in partValue.
const receiverBit = 31

func (v partValue) or(w partValue) partValue {
	if v.at == 0 && v.of == 0 {
		v.pos = w.pos
	}
	v.at |= w.at
	v.of |= w.of
	v.same |= w.same
	return v
}

// elem returns the value of an element of v, and list a value with v as an element.
func (v partValue) elem() partValue { return partValue{at: v.at >> 1, pos: v.pos} }

func (v partValue) list() partValue {
	if v.of != 0 {
		v.at |= 1
	}
	return partValue{at: v.at << 1, pos: v.pos}
}

// fresh returns the value of a copy of the slice v.
func (v partValue) fresh() partValue { return partValue{at: v.at &^ 1, pos: v.pos} }

// partInfo finds the variables, fields, and function results of a package that
// could hold subslices, so that writes through them can be reported. It does not
// consider the order of statements. Values of other packages' fields are unknown.
type partInfo struct {
	*program
	info    *types.Info
	fields  *fieldInfo
	vars    map[*types.Var]partValue // and fields
	params  map[*types.Var]uint32    // the bit of each parameter
	used    map[*types.Var]bool      // variables with values that others could refer to
	inits   map[*types.Var]ast.Expr
	stores  []func()
	changed bool
}

func (p *program) analyzeSubslices(s *source, fields *fieldInfo) *partInfo {
	a := &partInfo{
		program: p, info: s.info, fields: fields, vars: map[*types.Var]partValue{}, params: map[*types.Var]uint32{},
		used: map[*types.Var]bool{}, inits: map[*types.Var]ast.Expr{},
	}
	for _, file := range s.files {
		for _, d := range file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				ast.Inspect(d, a.visit)
				continue
			}
			fn, ok := a.info.Defs[fd.Name].(*types.Func)
			if !ok || fd.Body == nil {
				continue
			}
			sig := fn.Signature()
			if sig.Recv() != nil {
				a.params[sig.Recv()] = 1 << receiverBit
			}
			for i := range min(sig.Params().Len(), receiverBit) {
				a.params[sig.Params().At(i)] = 1 << i
			}
			ast.Inspect(fd.Body, a.visit)
			if sig.Results().Len() > 0 {
				facts := p.factsFor(funcKey(fn))
				facts.Parts = make([]partValue, sig.Results().Len())
				a.returns(fd.Body, sig, facts.Parts)
			}
		}
	}
	for a.changed = true; a.changed; {
		a.changed = false
		for _, store := range a.stores {
			store()
		}
	}
	return a
}

// update adds v to a value.
func (a *partInfo) update(at *partValue, v partValue) {
	if n := at.or(v); n.at != at.at || n.of != at.of || n.same != at.same {
		*at = n
		a.changed = true
	}
}

// returns adds what a function returns to its results.
func (a *partInfo) returns(body *ast.BlockStmt, sig *types.Signature, results []partValue) {
	holds := false
	for v := range sig.Results().Variables() {
		holds = holds || holdsSlices(v.Type())
	}
	if !holds {
		return
	}
	inspectFunc(body, func(n ast.Node) {
		r, ok := n.(*ast.ReturnStmt)
		if !ok {
			return
		}
		a.stores = append(a.stores, func() {
			for i := range results {
				switch {
				case len(r.Results) == 0:
					a.update(&results[i], a.vars[sig.Results().At(i)])
				case len(r.Results) == len(results):
					a.update(&results[i], a.value(r.Results[i]))
				default:
					a.update(&results[i], a.result(r.Results[0], i))
				}
			}
		})
	})
}

// holdsSlices reports whether values of type t could be or contain slices, other
// than in fields.
func holdsSlices(t types.Type) bool {
	if t == nil {
		return false
	}
	switch t := core(t).(type) {
	case *types.Slice, *types.Map, *types.Chan, *types.Array, *types.Signature, *types.Interface, *types.Tuple:
		return true
	case *types.Pointer:
		return holdsSlices(t.Elem())
	}
	return false
}

func (a *partInfo) visit(n ast.Node) bool {
	add := func(lhs ast.Expr, value func() partValue) {
		if t := a.info.TypeOf(lhs); t != nil && holdsSlices(t) {
			a.stores = append(a.stores, func() { a.store(lhs, value()) })
		}
	}
	assign := func(lhs, rhs ast.Expr) {
		if v := a.local(lhs); v != nil {
			a.inits[v] = rhs
			if _, ok := a.info.Defs[ast.Unparen(lhs).(*ast.Ident)]; !ok {
				a.inits[v] = nil // more than one value
			}
		}
		add(lhs, func() partValue {
			if a.reslices(lhs, rhs) {
				return partValue{}
			}
			if v := a.local(lhs); v != nil && !a.used[v] && !a.isNew(rhs) {
				a.used[v] = true
				a.changed = true
			}
			return a.value(rhs)
		})
	}
	several := func(lhs []ast.Expr, rhs ast.Expr) {
		for i, x := range lhs {
			if v := a.local(x); v != nil {
				a.used[v] = true
			}
			add(x, func() partValue { return a.result(rhs, i) })
		}
	}
	switch n := n.(type) {
	case *ast.AssignStmt:
		if len(n.Lhs) != len(n.Rhs) {
			several(n.Lhs, n.Rhs[0])
			break
		}
		if n.Tok == token.ASSIGN || n.Tok == token.DEFINE {
			for i, lhs := range n.Lhs {
				assign(lhs, n.Rhs[i])
			}
		}
	case *ast.ValueSpec:
		names := make([]ast.Expr, len(n.Names))
		for i, name := range n.Names {
			names[i] = name
			if len(n.Values) == len(n.Names) {
				assign(name, n.Values[i])
			}
		}
		if len(n.Values) == 1 && len(names) > 1 {
			several(names, n.Values[0])
		}
	case *ast.RangeStmt:
		value := n.Value
		t := a.info.TypeOf(n.X)
		if sig, ok := core(t).(*types.Signature); ok && sig.Params().At(0).Type().Underlying().(*types.Signature).Params().Len() == 1 {
			value = n.Key
		} else if _, ok := core(t).(*types.Chan); ok {
			value = n.Key
		}
		if value != nil {
			if v := a.local(value); v != nil {
				a.used[v] = true
			}
			add(value, func() partValue { return a.value(n.X).elem() })
		}
	case *ast.SendStmt:
		if holdsSlices(a.info.TypeOf(n.Value)) {
			a.stores = append(a.stores, func() { a.store(n.Chan, a.value(n.Value).list()) })
		}
	case *ast.CompositeLit:
		t := a.info.TypeOf(n)
		if elem, ok := deref(t); ok {
			t = elem // {} in a list of pointers
		}
		st, ok := core(t).(*types.Struct)
		if !ok {
			break
		}
		for i, e := range n.Elts {
			field, x := st.Field(i), e
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				field, _ = a.info.Uses[kv.Key.(*ast.Ident)].(*types.Var)
				x = kv.Value
			}
			if field != nil && holdsSlices(field.Type()) {
				a.stores = append(a.stores, func() { a.add(field, a.value(x)) })
			}
		}
	}
	return true
}

// local returns the local variable e, or nil if it is something else.
func (a *partInfo) local(e ast.Expr) *types.Var {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return nil
	}
	if v, _ := a.info.ObjectOf(id).(*types.Var); a.isLocal(v) {
		return v
	}
	return nil
}

func (a *partInfo) isLocal(v *types.Var) bool {
	vi := a.fields.vars[v]
	return vi != nil && vi.decl.fn != nil
}

func (a *partInfo) add(v *types.Var, value partValue) {
	v = v.Origin()
	if !a.isLocal(v) {
		if value.of != 0 {
			value.at |= 1
		}
		value.of, value.same = 0, 0 // parameters only mean something in their function
	}
	at := a.vars[v]
	a.update(&at, value)
	a.vars[v] = at
}

// store adds a value to what e could hold.
func (a *partInfo) store(e ast.Expr, value partValue) {
	if value.at == 0 && value.of|value.same == 0 {
		return
	}
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		if v, ok := a.info.ObjectOf(e).(*types.Var); ok {
			a.add(v, value)
		}
	case *ast.SelectorExpr:
		if v, ok := a.info.Uses[e.Sel].(*types.Var); ok {
			a.add(v, value)
		}
	case *ast.StarExpr:
		a.store(e.X, value)
	case *ast.IndexExpr:
		a.store(e.X, value.list())
	}
}

// reslices reports whether an assignment makes a slice smaller, like s = s[1:].
// The old slice is usually not used again, so the new one counts as its own,
// unless s is a variable whose elements belong to something else.
func (a *partInfo) reslices(lhs, rhs ast.Expr) bool {
	own := func(x ast.Expr) bool {
		v := a.local(lhs)
		return a.fields.sameSlice(lhs, x) && (v == nil || a.unshared(v))
	}
	if call, ok := ast.Unparen(rhs).(*ast.CallExpr); ok {
		return slices.ContainsFunc(call.Args, own) && !a.fields.isBuiltin(call, "append") // s = trim(s)
	}
	s, ok := ast.Unparen(rhs).(*ast.SliceExpr)
	if !ok {
		return false
	}
	if own(s.X) {
		return true
	}
	// old := *h; *h = old[1:]
	v := a.local(s.X)
	return v != nil && a.inits[v] != nil && a.fields.sameSlice(lhs, a.inits[v])
}

// unshared reports whether nothing else refers to the slice in a local variable.
func (a *partInfo) unshared(v *types.Var) bool {
	vi := a.fields.vars[v]
	return a.params[v] == 0 && !a.used[v] && !vi.captured && !vi.addrTaken && len(vi.shares) == 0
}

// isNew reports whether nothing else refers to the slice e.
func (a *partInfo) isNew(e ast.Expr) bool {
	e = ast.Unparen(e)
	switch e := e.(type) {
	case *ast.CompositeLit:
		return true
	case *ast.SliceExpr:
		return a.isNew(e.X)
	case *ast.Ident:
		if v := a.local(e); v != nil {
			vi := a.fields.vars[v]
			if !a.unshared(v) {
				return false
			}
			for _, r := range vi.returns {
				if r.pos == e.Pos() {
					return true
				}
			}
			return vi.lastUse(e.Pos())
		}
		return a.info.Types[e].IsNil()
	case *ast.CallExpr:
		if a.info.Types[e.Fun].IsType() {
			t := a.info.TypeOf(e.Args[0])
			return t != nil && isString(t) || a.isNew(e.Args[0])
		}
		v := a.value(e)
		return v.at&1 == 0 && v.of|v.same == 0 && a.fields.isFresh(e)
	}
	return false
}

// slice returns the value of a subslice of e.
func (a *partInfo) slice(e ast.Expr, pos token.Pos) partValue {
	v := a.value(e)
	if a.isNew(e) || a.returned(e) {
		return v
	}
	out := partValue{at: v.at, of: v.of | v.same, pos: pos}
	if p := a.local(e); p == nil || a.params[p] == 0 || a.used[p] {
		out.at |= 1
	}
	return out
}

// returned reports whether e is an unshared variable in return e[a:b].
func (a *partInfo) returned(e ast.Expr) bool {
	v := a.local(e)
	if v == nil || !a.unshared(v) {
		return false
	}
	fn := a.fields.vars[v].decl.fn
	var body *ast.BlockStmt
	switch fn := fn.(type) {
	case *ast.FuncDecl:
		body = fn.Body
	case *ast.FuncLit:
		body = fn.Body
	}
	found := false
	inspectFunc(body, func(n ast.Node) {
		if r, ok := n.(*ast.ReturnStmt); ok {
			for _, x := range r.Results {
				s, ok := ast.Unparen(x).(*ast.SliceExpr)
				found = found || ok && ast.Unparen(s.X) == ast.Unparen(e)
			}
		}
	})
	return found
}

// value returns where e could hold subslices.
func (a *partInfo) value(e ast.Expr) partValue {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		if v, ok := a.info.ObjectOf(e).(*types.Var); ok {
			value := a.vars[v.Origin()]
			value.same |= a.params[v]
			return value
		}
	case *ast.SelectorExpr:
		if v, ok := a.info.Uses[e.Sel].(*types.Var); ok {
			return a.vars[v.Origin()]
		}
	case *ast.StarExpr:
		return a.value(e.X)
	case *ast.UnaryExpr:
		switch e.Op {
		case token.AND:
			return a.value(e.X)
		case token.ARROW:
			return a.value(e.X).elem()
		}
	case *ast.TypeAssertExpr:
		return a.value(e.X)
	case *ast.IndexExpr:
		if tv := a.info.Types[e.X]; tv.IsValue() && holdsSlices(a.info.TypeOf(e)) {
			return a.value(e.X).elem()
		}
	case *ast.SliceExpr:
		if t := a.info.TypeOf(e.X); t != nil && !isString(t) {
			return a.slice(e.X, e.Pos())
		}
	case *ast.CompositeLit:
		var out partValue
		if !holdsSlices(a.info.TypeOf(e)) {
			break
		}
		for _, x := range e.Elts {
			if kv, ok := x.(*ast.KeyValueExpr); ok {
				x = kv.Value
			}
			out = out.or(a.value(x).list())
		}
		return out
	case *ast.FuncLit:
		// Its results are its elements.
		var out partValue
		inspectFunc(e.Body, func(n ast.Node) {
			if r, ok := n.(*ast.ReturnStmt); ok && len(r.Results) == 1 && holdsSlices(a.info.TypeOf(r.Results[0])) {
				out = out.or(a.value(r.Results[0]).list())
			}
		})
		return out
	case *ast.CallExpr:
		return a.result(e, 0)
	}
	return partValue{}
}

// result returns result i of a call, or the value of another expression that
// gives several.
func (a *partInfo) result(e ast.Expr, i int) partValue {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		if i > 0 {
			return partValue{} // ok
		}
		return a.value(e)
	}
	if a.info.Types[call.Fun].IsType() {
		return a.value(call.Args[0])
	}
	if a.fields.isBuiltin(call, "append") {
		// append can write to the old array too, but its result is used instead.
		out := a.value(call.Args[0]).fresh()
		for _, x := range call.Args[1:] {
			if !holdsSlices(a.info.TypeOf(x)) {
				break
			}
			if v := a.value(x); call.Ellipsis.IsValid() {
				out = out.or(v.fresh())
			} else {
				out = out.or(v.list())
			}
		}
		return out
	}
	fn := calledFunc(a.info, call)
	if fn == nil {
		if a.info.Types[call.Fun].IsBuiltin() {
			return partValue{}
		}
		return a.value(call.Fun).elem()
	}
	if fn.Pkg() == nil {
		return partValue{}
	}
	switch fn.Pkg().Path() + "." + fn.Name() {
	case "slices.Chunk":
		v := a.slice(call.Args[0], call.Pos())
		return v.list()
	case "slices.Collect":
		return a.value(call.Args[0])
	case "slices.Values", "slices.All", "slices.Clone", "maps.Values", "maps.All", "maps.Clone":
		return a.value(call.Args[0]).fresh()
	}
	f := a.facts[funcKey(fn)]
	if f == nil || i >= len(f.Parts) {
		return partValue{}
	}
	r := f.Parts[i]
	out := partValue{at: r.at, pos: call.Pos()}
	arg := func(bit int) ast.Expr {
		if sel, ok := withoutTypeArgs(a.info, call.Fun).(*ast.SelectorExpr); ok && bit == receiverBit {
			return sel.X
		}
		if variadic := fn.Signature().Variadic() && bit == fn.Signature().Params().Len()-1; variadic && !call.Ellipsis.IsValid() || bit >= len(call.Args) {
			return nil
		}
		return call.Args[bit]
	}
	for bit := range 32 {
		if (r.of|r.same)&(1<<bit) == 0 {
			continue
		}
		x := arg(bit)
		if x == nil {
			continue
		}
		if r.of&(1<<bit) != 0 {
			out = out.or(a.slice(x, call.Pos()))
		}
		if r.same&(1<<bit) != 0 {
			out = out.or(a.value(x))
		}
	}
	return out
}
