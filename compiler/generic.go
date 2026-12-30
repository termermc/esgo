package compiler

import (
	"go/ast"
	"go/types"
	"slices"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

// findKept finds the parameters of a generic function that could be used after
// it returns, because a nested function or a pointer refers to them.
func (l *lower) findKept(ctx *funcCtx) {
	for v, i := range ctx.params {
		if vi := l.vars[v]; vi != nil && typeParam(v.Type()) != nil && (vi.captured || vi.addrTaken) {
			l.setInt(ctx.facts.Keeps, i)
		}
	}
}

// keptOnce handles storing a variable whose type is a type parameter. It returns
// true if that is correct without a copy. If e is a parameter with no other use,
// the caller copies the value instead.
func (l *lower) keptOnce(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok || l.fn.parent != nil {
		return false
	}
	v, _ := l.info.ObjectOf(id).(*types.Var)
	i, isParam := l.fn.params[v]
	vi := l.vars[v]
	if vi != nil && vi.zero && vi.assigns == vi.fresh && (vi.lastUse(id.Pos()) || vi.onlyReturned(id.Pos())) {
		return true // a new value that nothing else refers to
	}
	if !isParam || vi == nil || len(vi.uses) != 1 || len(vi.uses[0].loops) > 0 || vi.assigns > 0 || i < 0 {
		return false
	}
	l.setInt(l.fn.facts.Keeps, i)
	return true
}

// anyPointer reports whether a pointer to t, a type parameter, could be either a
// box or the object itself. It is always a box if no struct or array is allowed.
func (l *lower) anyPointer(t types.Type) bool {
	tp := typeParam(t)
	return tp != nil && !onlyBoxed(tp.Constraint())
}

// onlyBoxed reports whether pointers to every type in a constraint are boxes.
func onlyBoxed(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Interface:
		// A type must satisfy all of these, so one is enough.
		for e := range u.EmbeddedTypes() {
			if onlyBoxed(e) {
				return true
			}
		}
		return false
	case *types.Union:
		for term := range u.Terms() {
			if !onlyBoxed(term.Type()) {
				return false
			}
		}
		return true
	case *types.Struct, *types.Array:
		return false
	}
	return typeParam(t) == nil
}

// argsMatter reports whether t is a generic struct whose type arguments change how it is
// copied, or compared if equal is set. The generated functions for that do not know them.
func (p *program) argsMatter(t types.Type, equal bool) bool {
	n := namedType(t)
	if n == nil || n.TypeArgs().Len() == 0 {
		return false
	}
	var differs func(generic, t types.Type) bool
	differs = func(generic, t types.Type) bool {
		if typeParam(generic) != nil {
			if typeParam(t) != nil {
				return false
			}
			return equal && (p.structType(t) != nil || isInterface(t)) || !equal && p.copied(t)
		}
		if a, ok := generic.Underlying().(*types.Array); ok {
			return differs(a.Elem(), t.Underlying().(*types.Array).Elem())
		}
		g, s := p.structType(generic), p.structType(t)
		if g == nil || s == nil {
			return false
		}
		for i := range g.NumFields() {
			if differs(g.Field(i).Type(), s.Field(i).Type()) {
				return true
			}
		}
		return false
	}
	return differs(n.Origin(), n)
}

// findHeld notes when a function copies or compares structs that contain a value whose type is
// a type parameter, since it cannot do that for all types.
func (l *lower) findHeld(ctx *funcCtx, f *ir.Func) {
	if len(ctx.tparams) == 0 {
		return
	}
	var held func(t types.Type, facts map[int]bool)
	held = func(t types.Type, facts map[int]bool) {
		if tp := typeParam(t); tp != nil {
			if i := slices.Index(ctx.tparams, tp); i >= 0 {
				l.setInt(facts, i)
			}
		} else if a, ok := t.Underlying().(*types.Array); ok {
			held(a.Elem(), facts)
		} else if s := l.structType(t); s != nil {
			for f := range s.Fields() {
				held(f.Type(), facts)
			}
		}
	}
	ir.Walk(f, func(n any) bool {
		switch n := n.(type) {
		case *ir.Copy:
			held(n.Type, ctx.facts.Stores)
		case *ir.Equal:
			held(n.Of, ctx.facts.Compares)
		}
		return true
	})
}

// boxFlag returns whether pointers to t are boxes, which is a hidden argument if
// t is a type parameter.
func (l *lower) boxFlag(t types.Type) ir.Expr {
	if l.anyPointer(t) {
		return l.hiddenLocal(typeParam(t), "boxed", "")
	}
	if l.needsBox(t) {
		return &ir.Lit{Text: "true"}
	}
	return &ir.Lit{Text: "false"}
}

// toPtr returns a pointer to a new variable that holds x.
func (l *lower) toPtr(x ir.Expr, t types.Type) ir.Expr {
	if l.anyPointer(t) {
		return &ir.ToPtr{X: x, Boxed: l.boxFlag(t)}
	}
	if l.needsBox(t) {
		return &ir.Box{X: x}
	}
	return x
}

// fieldPtr returns a pointer to x, a field or element of type t.
func (l *lower) fieldPtr(x ir.Expr, t types.Type) ir.Expr {
	if l.anyPointer(t) {
		return &ir.Cond{Test: l.boxFlag(t), A: &ir.FieldPtr{X: x}, B: ir.Clone(x, nil).(ir.Expr)}
	}
	return &ir.FieldPtr{X: x}
}

// sharedBox notes that a variable with a pointer to it starts with a value that
// something else could refer to. If its type is a type parameter, the value
// cannot be copied.
func (l *lower) sharedBox(local *ir.Local) {
	if t := l.varOf[local].Type(); local.Boxed && l.anyPointer(t) {
		if facts, i := l.tparamIndex(t); facts != nil {
			l.setInt(facts.Stores, i)
		}
	}
}

// returnPointer simplifies a function that only returns a pointer to its
// parameter: const v = { v: v$1 }; return v.
func returnPointer(body []ir.Stmt) []ir.Stmt {
	if len(body) != 2 {
		return body
	}
	d, isDeclare := body[0].(*ir.Declare)
	ret, isReturn := body[1].(*ir.Return)
	if !isDeclare || !isReturn || len(d.Locals) != 1 || !d.Locals[0].Boxed {
		return body
	}
	if ref, ok := ret.X.(*ir.LocalRef); !ok || ref.Local != d.Locals[0] {
		return body
	}
	ret.X = d.Inits[0]
	return body[1:]
}

// autoInline inlines tiny functions that need to know how pointers to a type
// parameter work, as if they had //js:inline. The caller usually knows that, so
// nothing remains to check while the program runs.
func (l *lower) autoInline(facts *funcFacts, f *ir.Func) {
	inline := false
	for h := range facts.Hidden {
		inline = inline || h.kind == "boxed"
	}
	var root any
	if len(f.Body) == 1 {
		switch s := f.Body[0].(type) {
		case *ir.Return:
			root = s.X
		case *ir.SetPtr:
			root = s
		}
	}
	if !inline || facts.Async || root == nil || root == ir.Expr(nil) {
		return
	}
	size := 0
	ir.Walk(root, func(n any) bool {
		size++
		switch n := n.(type) {
		case *ir.LocalRef, *ir.Lit, *ir.StrLit, *ir.Null, *ir.Undefined, *ir.Member, *ir.Binary, *ir.ToPtr, *ir.Deref, *ir.SetPtr:
		case *ir.Call:
			// Creating a zero value.
			if _, ok := n.Fun.(*ir.LocalRef); !ok || len(n.Args) > 0 {
				inline = false
			}
		default:
			inline = false
		}
		return inline
	})
	if !inline || size > 8 {
		return
	}
	body := &inlineBody{params: f.Params, rest: f.Rest}
	if s, ok := root.(*ir.SetPtr); ok {
		body.stmt = ir.Clone(s, nil).(ir.Stmt)
	} else {
		body.result = ir.Clone(root, nil)
	}
	if facts.Inline == nil {
		l.changed = true
	}
	facts.Inline = body
}
