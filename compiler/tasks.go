package compiler

import (
	"go/ast"
	"go/types"
)

// taskParam is a parameter that holds a function.
type taskParam struct {
	facts *funcFacts
	index int
	used  bool
	ok    bool // its uses allow it, if these arguments are tasks too
	needs []taskArg
}

// taskArg is a parameter of a function that is called.
type taskArg struct {
	fn    *types.Func
	index int
}

// analyzeTasks finds the parameters that can be async functions, although their type
// does not say so. The function must only call them in a goroutine that it starts, or
// pass them on to such a parameter, so that its callers do not have to wait. This does
// not depend on callers: those goroutines always wait for the function.
func (l *lower) analyzeTasks() {
	l.tasks = map[*types.Var]bool{}
	params := map[*types.Var]*taskParam{}
	for _, f := range l.src.files {
		for _, d := range f.Decls {
			d, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			fn, ok := l.info.Defs[d.Name].(*types.Func)
			if !ok {
				continue
			}
			found := false
			facts := l.factsFor(funcKey(fn))
			for i := range fn.Signature().Params().Len() {
				v := fn.Signature().Params().At(i)
				if l.isAsyncType(v.Type()) {
					facts.Tasks[i] = true
				} else if vi := l.vars[v]; d.Body != nil && l.src.external == "" && l.canBeTask(v.Type()) && vi != nil && vi.assigns == 0 && !vi.addrTaken {
					params[v] = &taskParam{facts: facts, index: i, ok: true}
					found = true
				}
			}
			if found {
				l.findTaskUses(d.Body, params)
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for v, p := range params {
			if !p.ok || !p.used || l.tasks[v] {
				continue
			}
			ready := true
			for _, a := range p.needs {
				ready = ready && l.factsFor(funcKey(a.fn)).Tasks[a.index]
			}
			if ready {
				l.tasks[v], p.facts.Tasks[p.index], changed = true, true, true
			}
		}
	}
}

// canBeTask reports whether t is a function type whose calls can be awaited. Structs
// could change while the function waits.
func (l *lower) canBeTask(t types.Type) bool {
	sig, ok := t.Underlying().(*types.Signature)
	if !ok || typeParam(t) != nil {
		return false
	}
	for p := range sig.Params().Variables() {
		if hasTypeParam(p.Type()) || l.copied(p.Type()) {
			return false
		}
	}
	return true
}

func (l *lower) findTaskUses(body *ast.BlockStmt, params map[*types.Var]*taskParam) {
	var path []ast.Node
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			path = path[:len(path)-1]
			return true
		}
		if id, ok := n.(*ast.Ident); ok {
			if v, ok := l.info.Uses[id].(*types.Var); ok && params[v] != nil {
				p := params[v]
				p.used = true
				p.ok = p.ok && l.taskUse(p, id, path)
			}
		}
		path = append(path, n)
		return true
	})
}

// taskUse reports whether a use of a parameter allows it to be async, if the arguments
// that it adds to p.needs are tasks.
func (l *lower) taskUse(p *taskParam, e ast.Expr, path []ast.Node) bool {
	parent := func() ast.Node {
		for len(path) > 0 {
			n := path[len(path)-1]
			path = path[:len(path)-1]
			paren, ok := n.(*ast.ParenExpr)
			if !ok {
				return n
			}
			e = paren
		}
		return nil
	}
	switch n := parent().(type) {
	case *ast.BinaryExpr:
		return l.info.Types[n.X].IsNil() || l.info.Types[n.Y].IsNil()
	case *ast.CallExpr:
		if n.Fun != e {
			return l.taskArg(p, n, e)
		}
		call := n
		e = n
		for {
			switch n := parent().(type) {
			case *ast.GoStmt:
				if n.Call == call {
					return true // directly started
				}
			case *ast.DeferStmt:
				return false
			case *ast.RangeStmt:
				if _, ok := l.info.TypeOf(n.X).Underlying().(*types.Signature); ok {
					return false // the loop's body is a function
				}
			case *ast.FuncLit:
				if l.lockedAt(n.Body, call) {
					return false
				}
				e = n
				c, ok := parent().(*ast.CallExpr)
				if !ok {
					return false
				}
				if c.Fun != e {
					return l.taskArg(p, c, e)
				}
				_, ok = parent().(*ast.GoStmt)
				return ok
			case nil:
				return false
			}
		}
	}
	return false
}

func (l *lower) taskArg(p *taskParam, call *ast.CallExpr, arg ast.Expr) bool {
	fn := calledFunc(l.info, call)
	if fn == nil {
		return false
	}
	for i, a := range call.Args {
		if a == arg && (!fn.Signature().Variadic() || i < fn.Signature().Params().Len()-1) {
			p.needs = append(p.needs, taskArg{fn, i})
			return true
		}
	}
	return false
}

// lockedAt reports whether a function could hold a mutex when it makes a call. Waiting
// there would let other code find it locked.
func (l *lower) lockedAt(body *ast.BlockStmt, call *ast.CallExpr) bool {
	c := &lockCheck{l: l, waits: map[ast.Node]string{call: "call"}, probe: true}
	c.list(body.List, map[lockKey]*heldLock{})
	return c.locked
}
