package compiler

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
)

// Callers never copy struct arguments, so a parameter that is not copied is the
// caller's own struct. A function must copy it if it uses the parameter after
// something that could have changed that struct. This file finds such uses.

// change is a point where a function could change values that it does not own.
type change struct {
	at     token.Pos     // when it has happened
	path   []ast.Node    // the nodes around it, outermost first
	call   *ast.CallExpr // what is called, or
	effect effects
	target ast.Expr // what is assigned, if anything
}

// paramUse is a point where a function uses a parameter.
type paramUse struct {
	at   token.Pos
	path []ast.Node
}

// effects describes what a function could change that belongs to its callers.
type effects struct {
	any    bool         // anything, because it runs code that is not known
	places []place      // the values it writes to
	params map[int]bool // function parameters that it calls
}

// place is a type of value that a function writes to.
type place struct {
	typ types.Type
	key string
}

// placeOf returns the place for a type. Its key describes the underlying type.
// Two versions of a package can be in use, so types cannot be compared directly.
func (l *lower) placeOf(t types.Type) place {
	if typeParam(t) != nil {
		return place{t, "$T"} // could be anything
	}
	return place{t, types.TypeString(l.stdType(t).Underlying(), nil)}
}

func (l *lower) placesOf(list []types.Type) []place {
	var out []place
	for _, t := range list {
		out = append(out, l.placeOf(t))
	}
	return out
}

// merge adds other to e, and reports whether that changed e.
func (e *effects) merge(other effects) bool {
	if e.any {
		return false
	}
	if other.any {
		*e = effects{any: true}
		return true
	}
	changed := false
	for _, p := range other.places {
		if !slices.ContainsFunc(e.places, func(have place) bool { return have.key == p.key }) {
			e.places = append(e.places, p)
			changed = true
		}
	}
	for i := range other.params {
		if !e.params[i] {
			if e.params == nil {
				e.params = map[int]bool{}
			}
			e.params[i] = true
			changed = true
		}
	}
	return changed
}

// analyzeEffects finds the effects of every function in a package. Those of the
// packages it imports must be known.
func (l *lower) analyzeEffects() {
	type function struct {
		node     ast.Node
		facts    *funcFacts
		changes  []change
		effects  effects          // what its code does
		readonly *types.Signature // set if annotated with //js:readonly
	}
	var fns []function
	l.methods = map[string][]*funcFacts{}
	for _, f := range l.src.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				fn, ok := l.info.Defs[n.Name].(*types.Func)
				if !ok {
					break
				}
				facts := l.factsFor(funcKey(fn))
				if n.Recv != nil {
					l.methods[fn.Name()] = append(l.methods[fn.Name()], facts)
				}
				var readonly *types.Signature
				if l.hasDirective(funcKey(fn), "readonly") {
					readonly = fn.Signature()
				}
				switch {
				case l.hasDirective(funcKey(fn), "async"):
					facts.Effects = effects{any: true} // other code runs while it waits
				case n.Body == nil || l.src.external != "":
					// The code of an external package is not what will run.
					facts.Effects = effects{any: true}
					if readonly != nil {
						facts.Effects = readonlyEffects(readonly)
					}
				default:
					fns = append(fns, function{node: n, facts: facts, changes: l.changesIn(n), readonly: readonly})
				}
			case *ast.FuncLit:
				fns = append(fns, function{node: n, facts: l.litFacts(n), changes: l.changesIn(n)})
			}
			return true
		})
	}
	for changed := true; changed; {
		changed = false
		for i := range fns {
			f := &fns[i]
			for _, c := range f.changes {
				if f.effects.merge(l.effectOf(f.node, c)) {
					changed = true
				}
				if l.recordWrites(f.node, f.facts, c) {
					changed = true
				}
			}
			visible := f.effects
			if f.readonly != nil {
				visible.places = nil // only to values it created
				if visible.any {
					visible = readonlyEffects(f.readonly)
				}
			}
			if f.facts.Effects.merge(visible) {
				changed = true
			}
		}
	}
}

// readonlyEffects returns the effects of a //js:readonly function whose code is
// not known. It is trusted to change nothing itself, but it could call its
// function arguments.
func readonlyEffects(sig *types.Signature) effects {
	var e effects
	if recv := sig.Recv(); recv != nil {
		if _, ok := core(recv.Type()).(*types.Signature); ok {
			return effects{any: true} // it could call its receiver
		}
	}
	for i := range sig.Params().Len() {
		t := sig.Params().At(i).Type()
		if s, ok := t.(*types.Slice); ok && sig.Variadic() && i == sig.Params().Len()-1 {
			t = s.Elem()
		}
		if _, ok := core(t).(*types.Signature); ok {
			if e.params == nil {
				e.params = map[int]bool{}
			}
			e.params[i] = true
		}
	}
	return e
}

// isReadonlyFunc reports whether t is a function type with //js:readonly.
func (l *lower) isReadonlyFunc(t types.Type) bool {
	if t == nil {
		return false
	}
	n := namedType(t)
	if n == nil || n.Obj().Pkg() == nil {
		return false
	}
	key := n.Obj().Pkg().Path() + "." + n.Obj().Name()
	return l.hasDirective(key, "readonly") && !l.hasDirective(key, "async")
}

// recordWrites records in facts if a change clearly writes to something that the
// function fn did not create.
func (l *lower) recordWrites(fn ast.Node, facts *funcFacts, c change) bool {
	changed := false
	add := func(e ast.Expr, pos token.Pos) {
		root, ok := l.outerRoot(fn, e)
		if _, have := facts.WritesTo[root]; !ok || have {
			return
		}
		if facts.WritesTo == nil {
			facts.WritesTo = map[int]token.Pos{}
		}
		facts.WritesTo[root] = pos
		changed = true
	}
	if c.target != nil {
		add(c.target, c.target.Pos())
	}
	if c.call == nil {
		return changed
	}
	callee := calledFunc(l.info, c.call)
	if callee == nil || callee.Pkg() == nil {
		return changed
	}
	if recv := callee.Signature().Recv(); recv != nil && isInterface(recv.Type()) {
		return changed
	}
	sel, _ := withoutTypeArgs(l.info, c.call.Fun).(*ast.SelectorExpr)
	if sel != nil {
		if s := l.info.Selections[sel]; s != nil && s.Kind() == types.MethodExpr {
			return changed
		}
	}
	for to := range l.factsFor(funcKey(callee)).WritesTo {
		switch {
		case to == toOuter:
			if _, have := facts.WritesTo[toOuter]; !have {
				if facts.WritesTo == nil {
					facts.WritesTo = map[int]token.Pos{}
				}
				facts.WritesTo[toOuter] = c.call.Pos()
				changed = true
			}
		case to == toReceiver && sel != nil:
			e := sel.X
			if _, isPtr := deref(l.info.TypeOf(e)); !isPtr {
				e = &ast.UnaryExpr{Op: token.AND, X: e}
			}
			add(e, c.call.Pos())
		case to >= 0 && to < len(c.call.Args) && !callee.Signature().Variadic():
			add(c.call.Args[to], c.call.Pos())
		}
	}
	return changed
}

// outerRoot finds which parameter or outer variable of fn leads to e. It reports
// false if e belongs to fn, or if that is not clear.
func (l *lower) outerRoot(fn ast.Node, e ast.Expr) (int, bool) {
	e = ast.Unparen(e)
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e = ast.Unparen(u.X)
		if v, _ := rootVar(l.info, e); v != nil && fn.Pos() <= v.Pos() && v.Pos() < fn.End() {
			return 0, false
		}
	}
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.StarExpr:
			e = x.X
			continue
		case *ast.IndexExpr:
			e = x.X
			continue
		case *ast.SelectorExpr:
			if l.info.Selections[x] != nil {
				e = x.X
				continue
			}
			e = x.Sel // a variable of another package
			continue
		case *ast.Ident:
			v, ok := l.info.ObjectOf(x).(*types.Var)
			if !ok {
				return 0, false
			}
			if v.Pos() < fn.Pos() || fn.End() <= v.Pos() {
				return toOuter, true
			}
			if vi := l.vars[v]; vi != nil && (vi.assigns > 0 || vi.addrTaken) {
				return 0, false
			}
			if d, ok := fn.(*ast.FuncDecl); ok && d.Recv != nil && len(d.Recv.List[0].Names) > 0 && l.info.Defs[d.Recv.List[0].Names[0]] == v {
				return toReceiver, true
			}
			i := paramIndex(l.info, fn, v)
			return i, i >= 0
		}
		return 0, false
	}
}

// breaksReadonly describes how a function breaks the promise of //js:readonly,
// or returns "" if that is not known.
func breaksReadonly(f *funcFacts) (string, token.Pos) {
	if f.Async {
		return "waits, so other code can run", token.NoPos
	}
	for _, to := range slices.Sorted(maps.Keys(f.WritesTo)) {
		what := "a parameter"
		switch to {
		case toOuter:
			what = "a variable declared outside it"
		case toReceiver:
			what = "its receiver"
		}
		return "writes to " + what, f.WritesTo[to]
	}
	return "", token.NoPos
}

// checkReadonlyMethods reports methods of the concrete type from that break the
// promise of a //js:readonly method in the interface type to.
func (l *lower) checkReadonlyMethods(n ast.Node, from, to types.Type) {
	iface, ok := to.Underlying().(*types.Interface)
	if !ok || from == nil || isInterface(from) || typeParam(from) != nil {
		return
	}
	for m := range iface.Methods() {
		if !l.methodDirective(m, "readonly") {
			continue
		}
		obj, _, _ := types.LookupFieldOrMethod(from, true, m.Pkg(), m.Name())
		fn, ok := obj.(*types.Func)
		if !ok || isInterface(fn.Signature().Recv().Type()) {
			continue
		}
		if how, _ := breaksReadonly(l.factsFor(funcKey(fn))); how != "" {
			l.errorf(n, "%s cannot be used as %s, because its method %s must be readonly, but %s", l.typeName(from), l.typeName(to), m.Name(), how)
		}
	}
}

// checkReadonlyFunc reports a function that is given the //js:readonly type t,
// but breaks its promise.
func (l *lower) checkReadonlyFunc(e ast.Expr, t types.Type) {
	if !l.isReadonlyFunc(t) {
		return
	}
	var facts *funcFacts
	switch x := withoutTypeArgs(l.info, e).(type) {
	case *ast.FuncLit:
		facts = l.litFacts(x)
	case *ast.Ident:
		switch obj := l.info.ObjectOf(x).(type) {
		case *types.Func:
			facts = l.factsFor(funcKey(obj))
		case *types.Var:
			if vi := l.vars[obj]; vi != nil && vi.lit != nil && vi.assigns == 0 {
				facts = l.litFacts(vi.lit)
			}
		}
	case *ast.SelectorExpr:
		if fn, ok := l.info.Uses[x.Sel].(*types.Func); ok {
			if recv := fn.Signature().Recv(); recv == nil || !isInterface(recv.Type()) {
				facts = l.factsFor(funcKey(fn))
			}
		}
	}
	if facts == nil {
		return
	}
	if how, _ := breaksReadonly(facts); how != "" {
		l.errorf(e, "%s must be readonly, but this function %s", l.typeName(t), how)
	}
}

func (l *lower) litFacts(lit *ast.FuncLit) *funcFacts {
	return l.factsFor(l.src.path + ".lit$" + itoa(int(lit.Pos())))
}

// effectOf returns what a change in the function fn could affect.
func (l *lower) effectOf(fn ast.Node, c change) effects {
	if c.call == nil {
		return c.effect
	}
	if l.info.Types[c.call.Fun].IsType() {
		return effects{}
	}
	callee := calledFunc(l.info, c.call)
	if callee == nil {
		if t := l.info.TypeOf(c.call.Fun); l.isReadonlyFunc(t) {
			sig := t.Underlying().(*types.Signature)
			return l.withArgs(fn, c.call, sig, readonlyEffects(sig))
		}
		return l.funcEffects(fn, c.call.Fun)
	}
	if harmless, known := l.stdEffects(callee); known {
		var e effects
		if !harmless {
			e.any = true
			return e
		}
		for _, arg := range c.call.Args {
			if _, ok := core(l.info.TypeOf(arg)).(*types.Signature); ok && callee.Pkg().Path() != "time" {
				e.merge(l.funcEffects(fn, arg))
			}
		}
		return e
	}
	if sel, ok := withoutTypeArgs(l.info, c.call.Fun).(*ast.SelectorExpr); ok {
		if s := l.info.Selections[sel]; s != nil && s.Kind() == types.MethodExpr {
			return effects{any: true}
		}
	}
	return l.withArgs(fn, c.call, callee.Signature(), l.calleeEffects(callee))
}

// withArgs adds the effects of the function arguments of a call in fn to the
// effects of what it calls.
func (l *lower) withArgs(fn ast.Node, call *ast.CallExpr, sig *types.Signature, callee effects) effects {
	e := effects{any: callee.any, places: slices.Clone(callee.places)}
	for i := range callee.params {
		args := call.Args
		variadic := sig.Variadic() && i == sig.Params().Len()-1
		switch {
		case call.Ellipsis.IsValid(), len(args) == 1 && isTuple(l.info.TypeOf(args[0])):
			return effects{any: true}
		case variadic:
			args = args[i:]
		default:
			args = args[i : i+1]
		}
		for _, arg := range args {
			e.merge(l.funcEffects(fn, arg))
		}
	}
	return e
}

// calleeEffects returns the effects of a named function or method.
func (l *lower) calleeEffects(fn *types.Func) effects {
	if fn.Pkg() == nil {
		return effects{any: true}
	}
	if recv := fn.Signature().Recv(); recv != nil && isInterface(recv.Type()) {
		if l.methodDirective(fn, "readonly") && !l.methodDirective(fn, "async") {
			return readonlyEffects(fn.Signature())
		}
		// Only the package that declares an unexported method can implement it.
		if fn.Exported() || fn.Pkg() != l.src.types {
			return effects{any: true}
		}
		var e effects
		for _, facts := range l.methods[fn.Name()] {
			e.merge(facts.Effects)
		}
		if len(e.params) > 0 {
			e.any = true
		}
		return e
	}
	if l.sources[fn.Pkg().Path()] == nil {
		return effects{any: true}
	}
	return l.factsFor(funcKey(fn)).Effects
}

// funcEffects returns the effects of calling a function value.
func (l *lower) funcEffects(fn ast.Node, e ast.Expr) effects {
	e = ast.Unparen(e)
	if t := l.info.TypeOf(e); l.isReadonlyFunc(t) {
		if known := readonlyEffects(t.Underlying().(*types.Signature)); len(known.params) == 0 {
			return known
		}
		return effects{any: true}
	}
	facts := (*funcFacts)(nil)
	switch x := e.(type) {
	case *ast.FuncLit:
		facts = l.litFacts(x)
	case *ast.Ident:
		switch obj := l.info.ObjectOf(x).(type) {
		case *types.Nil:
			return effects{}
		case *types.Func:
			known := l.calleeEffects(obj)
			if len(known.params) > 0 {
				return effects{any: true}
			}
			return known
		case *types.Var:
			vi := l.vars[obj]
			if vi == nil || vi.assigns > 0 || vi.addrTaken {
				break
			}
			if vi.lit != nil && obj.Parent() != l.src.types.Scope() {
				facts = l.litFacts(vi.lit)
			} else if i := paramIndex(l.info, fn, obj); i >= 0 {
				return effects{params: map[int]bool{i: true}}
			}
		}
	}
	if facts == nil {
		return effects{any: true}
	}
	if len(facts.Effects.params) > 0 {
		return effects{any: true} // its arguments are not followed
	}
	return facts.Effects
}

// paramIndex returns the index of a function's parameter v, or -1.
func paramIndex(info *types.Info, fn ast.Node, v *types.Var) int {
	var typ *ast.FuncType
	switch fn := fn.(type) {
	case *ast.FuncDecl:
		typ = fn.Type
	case *ast.FuncLit:
		typ = fn.Type
	}
	i := 0
	for _, f := range typ.Params.List {
		if _, ok := f.Type.(*ast.Ellipsis); ok {
			return -1
		}
		for _, name := range f.Names {
			if info.Defs[name] == v {
				return i
			}
			i++
		}
		if len(f.Names) == 0 {
			i++
		}
	}
	return -1
}

// changesIn finds the changes in the body of a function.
func (l *lower) changesIn(fn ast.Node) []change {
	var changes []change
	l.walkBody(fn, func(n ast.Node, path []ast.Node) {
		add := func(at token.Pos, e effects) {
			changes = append(changes, change{at: at, path: slices.Clone(path), effect: e})
		}
		write := func(at token.Pos, target ast.Expr) {
			if places := l.writtenPlaces(fn, target); len(places) > 0 {
				add(at, effects{places: l.placesOf(places)})
				changes[len(changes)-1].target = target
			}
		}
		switch n := n.(type) {
		case *ast.CallExpr:
			switch l.builtinName(n) {
			case "":
				changes = append(changes, change{at: n.End(), path: slices.Clone(path), call: n})
				if callee := calledFunc(l.info, n); callee != nil && funcKey(callee) == "errors.As" {
					if x := asTarget(n); x != nil {
						write(n.End(), x)
					} else {
						add(n.End(), effects{any: true})
					}
				} else if callee != nil && callee.Pkg() != nil && isUnmarshal(callee) && len(n.Args) >= 2 {
					target := ast.Unparen(n.Args[1])
					own := false
					if x := asTarget(n); x != nil {
						v, _ := rootVar(l.info, x)
						own = v != nil && fn.Pos() <= v.Pos() && v.Pos() < fn.End()
						target = x
					}
					add(n.End(), l.decodeEffects(l.info.TypeOf(n.Args[1]), own))
					if !own {
						changes[len(changes)-1].target = target
					}
				}
			case "copy", "clear":
				if s, ok := core(l.info.TypeOf(n.Args[0])).(*types.Slice); ok {
					if places := objectParts(s.Elem()); len(places) > 0 {
						add(n.End(), effects{places: l.placesOf(places)})
					}
				}
			}
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				write(n.End(), lhs)
			}
		case *ast.IncDecStmt:
			write(n.End(), n.X)
		case *ast.SendStmt, *ast.SelectStmt:
			add(n.End(), effects{any: true})
		case *ast.UnaryExpr:
			if n.Op == token.ARROW {
				add(n.End(), effects{any: true})
			}
		case *ast.RangeStmt:
			path = append(slices.Clone(path), n)
			switch core(l.info.TypeOf(n.X)).(type) {
			case *types.Chan, *types.Signature:
				add(n.X.End(), effects{any: true})
			}
			if n.Tok == token.ASSIGN {
				for _, e := range []ast.Expr{n.Key, n.Value} {
					if e != nil {
						write(n.X.End(), e)
					}
				}
			}
		}
	})
	return changes
}

func isUnmarshal(fn *types.Func) bool {
	path := fn.Pkg().Path()
	return fn.Name() == "Unmarshal" && (path == jsonPath || path == jsonPath+"/v2")
}

// decodeEffects returns what decoding JSON into a pointer of type t can change. If the
// target is the function's own variable, that is only what the variable points to.
func (l *lower) decodeEffects(t types.Type, own bool) effects {
	var e effects
	seen := map[string]bool{}
	var visit func(t types.Type, own bool)
	visit = func(t types.Type, own bool) {
		for _, part := range parts(t) {
			p := l.placeOf(part)
			if typeParam(part) == nil {
				if m := jsonMethod(part, "Unmarshal"); m != "" && !isTime(part) {
					e.any = true // the method could do anything
				}
			}
			switch u := part.Underlying().(type) {
			case *types.Pointer:
				if !seen[p.key] {
					seen[p.key] = true
					visit(u.Elem(), false)
				}
				continue
			case *types.Struct, *types.Array:
			default:
				if typeParam(part) == nil {
					continue
				}
			}
			if !own {
				e.places = append(e.places, p)
			}
		}
	}
	if elem, ok := deref(t); ok {
		visit(elem, own)
	} else {
		e.any = true
	}
	if e.any {
		return effects{any: true}
	}
	return e
}

// changesPart reports whether the current function assigns to the part of its own variable
// that e refers to. changesIn leaves these out, since callers cannot see them. If loop is
// set, only assignments in it count.
func (l *lower) changesPart(e ast.Expr, loop *ast.RangeStmt) bool {
	from, _ := rootVar(l.info, e)
	if from == nil {
		return false
	}
	switch core(l.info.TypeOf(e)).(type) {
	case *types.Struct, *types.Array:
	default:
		return false // a loop over a slice, whose items are not in the variable
	}
	path := partPath(l.info, e)
	found := false
	write := func(at token.Pos, target ast.Expr, inPlace bool) {
		if target == nil || loop != nil && (at <= loop.X.End() || loop.End() < at) {
			return
		}
		v, direct := rootVar(l.info, target)
		if v != from {
			return
		}
		if vi := l.vars[v]; direct && !inPlace && (vi == nil || !vi.addrTaken) {
			return // the variable gets another struct
		}
		other := partPath(l.info, target)
		n := min(len(path), len(other))
		found = found || slices.Equal(path[:n], other[:n])
	}
	l.walkBody(l.fn.node, func(n ast.Node, _ []ast.Node) {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				write(n.End(), lhs, false)
			}
		case *ast.IncDecStmt:
			write(n.End(), n.X, false)
		case *ast.RangeStmt:
			if n.Tok == token.ASSIGN {
				write(n.X.End(), n.Key, false)
				write(n.X.End(), n.Value, false)
			}
		case *ast.CallExpr:
			if fn := calledFunc(l.info, n); fn != nil && fn.Pkg() != nil && (funcKey(fn) == "errors.As" || isUnmarshal(fn)) {
				write(n.End(), asTarget(n), isUnmarshal(fn))
			}
		}
	})
	return found
}

// partPath returns the fields and indexes that lead from a variable to e. All indexes of an
// array count as the same one.
func partPath(info *types.Info, e ast.Expr) []int {
	var path []int
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.SelectorExpr:
			sel := info.Selections[x]
			if sel == nil {
				return path
			}
			path = append(slices.Clone(sel.Index()), path...)
			e = x.X
		case *ast.IndexExpr:
			path = append([]int{-1}, path...)
			e = x.X
		default:
			return path
		}
	}
}

// walkBody calls f for each node in the body of a function, with the nodes around
// it. It skips nested functions, which run only when something calls them.
func (l *lower) walkBody(fn ast.Node, f func(n ast.Node, path []ast.Node)) {
	body := funcBody(fn)
	if body == nil {
		return
	}
	var path []ast.Node
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			path = path[:len(path)-1]
			return true
		}
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		f(n, path)
		path = append(path, n)
		return true
	})
}

// seesChanges reports whether the current function could observe a change made
// to the caller's value of its parameter v.
func (l *lower) seesChanges(v *types.Var) bool {
	var uses []paramUse
	l.walkBody(l.fn.node, func(n ast.Node, path []ast.Node) {
		if id, ok := n.(*ast.Ident); ok && l.info.Uses[id] == v {
			uses = append(uses, paramUse{l.useEnd(id, path), slices.Clone(path)})
		}
	})
	if len(uses) == 0 {
		return false
	}
	for _, c := range l.changesIn(l.fn.node) {
		if slices.ContainsFunc(uses, func(u paramUse) bool { return happensBefore(c, u) }) &&
			l.affects(l.effectOf(l.fn.node, c), v.Type()) {
			return true
		}
	}
	return false
}

// affects reports whether e could change a value of type t.
func (l *lower) affects(e effects, t types.Type) bool {
	if e.any || len(e.params) > 0 {
		return true
	}
	for _, part := range parts(t) {
		p := l.placeOf(part)
		for _, place := range e.places {
			if l.sameShape(p, place) {
				return true
			}
		}
	}
	return false
}

func funcBody(n ast.Node) *ast.BlockStmt {
	switch n := n.(type) {
	case *ast.FuncDecl:
		return n.Body
	case *ast.FuncLit:
		return n.Body
	}
	return nil
}

// useEnd returns when a use of a parameter is over. A field is read at once, but
// a struct passed to a function is used until the call starts, after the other
// arguments are evaluated.
func (l *lower) useEnd(id *ast.Ident, path []ast.Node) token.Pos {
	var e ast.Expr = id
	for i := len(path) - 1; i >= 0; i-- {
		switch p := path[i].(type) {
		case *ast.ParenExpr:
			e = p
			continue
		case *ast.SelectorExpr:
			if sel := l.info.Selections[p]; sel != nil && sel.Kind() == types.MethodVal {
				for j := i - 1; j >= 0 && j >= i-2; j-- {
					if call, ok := path[j].(*ast.CallExpr); ok && withoutTypeArgs(l.info, call.Fun) == p {
						return call.End()
					}
				}
				return p.End()
			}
			if l.copied(l.info.TypeOf(p)) {
				e = p
				continue
			}
			return p.End()
		case *ast.IndexExpr:
			if p.X == e && l.copied(l.info.TypeOf(p)) {
				e = p
				continue
			}
			return p.End()
		case *ast.CallExpr:
			if l.info.Types[p.Fun].IsType() {
				e = p
				continue
			}
			return p.End()
		case *ast.BinaryExpr:
			return p.End() + 1 // compared after evaluating both sides
		case *ast.SwitchStmt:
			return p.End()
		case *ast.RangeStmt:
			// The loop reads the elements of an array as it runs.
			return p.End()
		}
		break
	}
	return e.End()
}

// happensBefore reports whether c could happen before the use u.
func happensBefore(c change, u paramUse) bool {
	cd, ud := deferOf(c.path), deferOf(u.path)
	if ud != nil {
		// Deferred calls run last, but evaluate their arguments first.
		return cd != ud || commonPathLoop(c.path, u.path)
	}
	if cd != nil {
		return false
	}
	if commonPathLoop(c.path, u.path) {
		return true
	}
	if c.at >= u.at {
		return false
	}
	// The first nodes that differ show whether both can run.
	i := 0
	for i < len(c.path) && i < len(u.path) && c.path[i] == u.path[i] {
		i++
	}
	if i > 0 && i < len(c.path) && i < len(u.path) {
		switch p := c.path[i-1].(type) {
		case *ast.IfStmt:
			if c.path[i] == p.Body && u.path[i] == p.Else {
				return false
			}
		case *ast.BlockStmt:
			a, ok := c.path[i].(*ast.CaseClause)
			if _, other := u.path[i].(*ast.CaseClause); ok && other && inList(a.Body, c) && !fallsThrough(p) {
				return false
			}
		}
	}
	for _, n := range c.path[i:] {
		switch n := n.(type) {
		case *ast.BlockStmt:
			if alwaysReturns(n.List) {
				return false
			}
		case *ast.CaseClause:
			if inList(n.Body, c) && alwaysReturns(n.Body) {
				return false
			}
		}
	}
	return true
}

func inList(list []ast.Stmt, c change) bool {
	return len(list) > 0 && list[0].Pos() < c.at
}

func fallsThrough(n ast.Node) bool {
	found := false
	inspectFunc(n, func(n ast.Node) {
		if b, ok := n.(*ast.BranchStmt); ok && b.Tok == token.FALLTHROUGH {
			found = true
		}
	})
	return found
}

// alwaysReturns reports whether statements end the function, with no way out of
// them before that.
func alwaysReturns(list []ast.Stmt) bool {
	if len(list) == 0 {
		return false
	}
	if _, ok := list[len(list)-1].(*ast.ReturnStmt); !ok {
		return false
	}
	leaves := false
	for _, s := range list {
		inspectFunc(s, func(n ast.Node) {
			if _, ok := n.(*ast.BranchStmt); ok {
				leaves = true
			}
		})
	}
	return !leaves
}

func deferOf(path []ast.Node) *ast.DeferStmt {
	for _, n := range path {
		if d, ok := n.(*ast.DeferStmt); ok {
			return d
		}
	}
	return nil
}

// commonPathLoop reports whether two nodes are in the same loop. The operand of
// range is evaluated once, before its loop.
func commonPathLoop(a, b []ast.Node) bool {
	for i := 0; i < len(a) && i < len(b) && a[i] == b[i]; i++ {
		switch n := a[i].(type) {
		case *ast.ForStmt:
			return true
		case *ast.RangeStmt:
			operand := func(p []ast.Node) bool {
				return i+1 < len(p) && p[i+1] == n.X
			}
			if !operand(a) && !operand(b) {
				return true
			}
		}
	}
	return false
}

// stdEffects reports whether a function of the standard library cannot change any
// struct of the program, except by calling its arguments. It reports known as
// false if that must be found from esgo's version of the function.
func (l *lower) stdEffects(fn *types.Func) (harmless, known bool) {
	if fn.Pkg() == nil {
		return false, false
	}
	switch path := fn.Pkg().Path(); path {
	case "math", "strconv", "cmp", "slices":
		return true, true
	case "strings":
		if fn.Signature().Recv() == nil {
			return true, true
		}
	case "errors":
		if fn.Name() == "New" {
			return true, true
		}
	case "time":
		// AfterFunc calls its argument later, not during the call.
		return fn.Name() != "Sleep", true
	case metaPath:
		return fn.Name() != "Await" && fn.Name() != "MustAwait" && fn.Name() != "Async" && !isDyn(fn), true
	}
	return false, false
}

// writtenPlaces returns the types of the values that assigning to target changes,
// unless they belong to a variable of the function fn.
func (l *lower) writtenPlaces(fn ast.Node, target ast.Expr) []types.Type {
	target = ast.Unparen(target)
	if l.info.TypeOf(target) == nil {
		return nil // the blank identifier, or x in switch x := y.(type)
	}
	if v, _ := rootVar(l.info, target); v != nil && fn.Pos() <= v.Pos() && v.Pos() < fn.End() {
		return nil
	}
	var places []types.Type
	switch e := target.(type) {
	case *ast.SelectorExpr:
		if sel := l.info.Selections[e]; sel != nil {
			// The struct that holds the field, which could be embedded.
			holder := sel.Recv()
			for i, field := range sel.Index() {
				if elem, ok := deref(holder); ok {
					holder = elem
				}
				if s, ok := core(holder).(*types.Struct); ok && i < len(sel.Index())-1 {
					holder = s.Field(field).Type()
				}
			}
			places = append(places, holder)
		}
	case *ast.IndexExpr:
		holder := l.info.TypeOf(e.X)
		if elem, ok := deref(holder); ok {
			holder = elem
		}
		switch core(holder).(type) {
		case *types.Map:
			return nil // replaces the element
		case *types.Array:
			places = append(places, holder)
		}
	case *ast.StarExpr:
		places = append(places, l.info.TypeOf(e)) // could point to a field
	}
	// Assigning a struct can replace its contents.
	return append(places, objectParts(l.info.TypeOf(target))...)
}

// objectParts returns the types of the structs and arrays in a value of type t.
func objectParts(t types.Type) []types.Type {
	return slices.DeleteFunc(parts(t), func(p types.Type) bool {
		if typeParam(p) != nil {
			return false
		}
		switch p.Underlying().(type) {
		case *types.Struct, *types.Array:
			return false
		}
		return true
	})
}

// parts returns t and the types of all values stored directly inside it.
func parts(t types.Type) []types.Type {
	out := []types.Type{t}
	if typeParam(t) != nil {
		return out
	}
	switch u := t.Underlying().(type) {
	case *types.Struct:
		for i := range u.NumFields() {
			out = append(out, parts(u.Field(i).Type())...)
		}
	case *types.Array:
		out = append(out, parts(u.Elem())...)
	}
	return out
}

// sameShape reports whether a pointer to an a could point to a b.
func (l *lower) sameShape(p, q place) bool {
	if p.key == q.key || typeParam(p.typ) != nil || typeParam(q.typ) != nil {
		return true
	}
	a, b := l.stdType(p.typ).Underlying(), l.stdType(q.typ).Underlying()
	if !hasTypeParam(a) && !hasTypeParam(b) {
		return false
	}
	// One is from a generic function. Compare only what does not depend on types.
	x, ok1 := a.(*types.Struct)
	y, ok2 := b.(*types.Struct)
	if !ok1 || !ok2 {
		return ok1 == ok2
	}
	if x.NumFields() != y.NumFields() {
		return false
	}
	for i := range x.NumFields() {
		if x.Field(i).Name() != y.Field(i).Name() {
			return false
		}
	}
	return true
}

// hasTypeParam reports whether t mentions a type parameter.
func hasTypeParam(t types.Type) bool {
	switch t := types.Unalias(t).(type) {
	case *types.TypeParam:
		return true
	case *types.Named:
		for arg := range t.TypeArgs().Types() {
			if hasTypeParam(arg) {
				return true
			}
		}
		return t.TypeArgs().Len() == 0 && t.TypeParams().Len() > 0
	case *types.Struct:
		for f := range t.Fields() {
			if hasTypeParam(f.Type()) {
				return true
			}
		}
	case *types.Map:
		return hasTypeParam(t.Key()) || hasTypeParam(t.Elem())
	case *types.Signature:
		return hasTypeParam(t.Params()) || hasTypeParam(t.Results())
	case *types.Tuple:
		for v := range t.Variables() {
			if hasTypeParam(v.Type()) {
				return true
			}
		}
	case interface{ Elem() types.Type }:
		return hasTypeParam(t.Elem())
	}
	return false
}
