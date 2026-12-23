package compiler

import (
	"go/ast"
	"go/types"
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
	if vi != nil && vi.zero && vi.assigns == 0 && vi.lastUse(id.Pos()) {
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

// boxFlag returns whether pointers to t are boxes, which is a hidden argument if
// t is a type parameter.
func (l *lower) boxFlag(t types.Type) Expr {
	if l.anyPointer(t) {
		return l.hiddenLocal(typeParam(t), "boxed", "")
	}
	if l.needsBox(t) {
		return &Lit{"true"}
	}
	return &Lit{"false"}
}

// toPtr returns a pointer to a new variable that holds x.
func (l *lower) toPtr(x Expr, t types.Type) Expr {
	if l.anyPointer(t) {
		return &ToPtr{x, l.boxFlag(t)}
	}
	if l.needsBox(t) {
		return &Box{x}
	}
	return x
}

// fieldPtr returns a pointer to x, a field or element of type t.
func (l *lower) fieldPtr(x Expr, t types.Type) Expr {
	if l.anyPointer(t) {
		return &Cond{l.boxFlag(t), &FieldPtr{x}, clone(x, nil).(Expr)}
	}
	return &FieldPtr{x}
}

// sharedBox notes that a variable with a pointer to it starts with a value that
// something else could refer to. If its type is a type parameter, the value
// cannot be copied.
func (l *lower) sharedBox(local *Local) {
	if t := l.varOf[local].Type(); local.Boxed && l.anyPointer(t) {
		if facts, i := l.tparamIndex(t); facts != nil {
			l.setInt(facts.Stores, i)
		}
	}
}

// returnPointer simplifies a function that only returns a pointer to its
// parameter: const v = { v: v$1 }; return v.
func returnPointer(body []Stmt) []Stmt {
	if len(body) != 2 {
		return body
	}
	d, isDeclare := body[0].(*Declare)
	ret, isReturn := body[1].(*Return)
	if !isDeclare || !isReturn || len(d.Locals) != 1 || !d.Locals[0].Boxed {
		return body
	}
	if ref, ok := ret.X.(*LocalRef); !ok || ref.Local != d.Locals[0] {
		return body
	}
	ret.X = d.Inits[0]
	return body[1:]
}

// autoInline inlines tiny functions that need to know how pointers to a type
// parameter work, as if they had //js:inline. The caller usually knows that, so
// nothing remains to check while the program runs.
func (l *lower) autoInline(facts *FuncFacts, f *Func) {
	inline := false
	for h := range facts.Hidden {
		inline = inline || h.kind == "boxed"
	}
	var root any
	if len(f.Body) == 1 {
		switch s := f.Body[0].(type) {
		case *Return:
			root = s.X
		case *SetPtr:
			root = s
		}
	}
	if !inline || facts.Async || root == nil || root == Expr(nil) {
		return
	}
	size := 0
	walk(root, func(n any) bool {
		size++
		switch n := n.(type) {
		case *LocalRef, *Lit, *StrLit, *Null, *Undefined, *Member, *Binary, *ToPtr, *Deref, *SetPtr:
		case *Call:
			// Creating a zero value.
			if _, ok := n.Fun.(*LocalRef); !ok || len(n.Args) > 0 {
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
	if s, ok := root.(*SetPtr); ok {
		body.stmt = clone(s, nil).(Stmt)
	} else {
		body.result = clone(root, nil)
	}
	if facts.Inline == nil {
		l.changed = true
	}
	facts.Inline = body
}
