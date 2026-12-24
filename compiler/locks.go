package compiler

import (
	"go/ast"
	"go/types"
	"maps"
)

// lockCheck reports waiting while a sync.Mutex or sync.RWMutex is locked, since their
// methods do not wait in JavaScript. It only looks at one function, and only where that
// function clearly locks and unlocks. Lock panics in the other cases.
type lockCheck struct {
	l     *lower
	waits map[ast.Node]string // what waits, by where
	// probe only sets locked, if a mutex could be held at one of waits.
	probe, locked bool
}

// lockKey is a mutex as the code refers to it, such as c.mu.
type lockKey struct {
	root types.Object
	expr string
	read bool
}

type heldLock struct {
	deferred bool       // it is unlocked when the function returns
	waits    []ast.Node // since it was locked
}

// list checks statements that run with some mutexes held, and updates held.
func (c *lockCheck) list(list []ast.Stmt, held map[lockKey]*heldLock) {
	for _, s := range list {
		c.stmt(s, held)
	}
}

func (c *lockCheck) stmt(s ast.Stmt, held map[lockKey]*heldLock) {
	switch s := s.(type) {
	case *ast.ExprStmt:
		if key, locks, ok := c.lockCall(s.X); ok {
			if locks {
				held[key] = &heldLock{}
			} else if h := held[key]; h != nil {
				c.report(key, h)
				delete(held, key)
			}
			return
		}
	case *ast.DeferStmt:
		ast.Inspect(s, func(n ast.Node) bool {
			if e, ok := n.(ast.Expr); ok {
				if key, locks, ok := c.lockCall(e); ok && !locks && held[key] != nil {
					held[key].deferred = true
					c.report(key, held[key])
				}
			}
			return true
		})
		// It runs before the calls that were deferred earlier.
		ast.Inspect(s, func(n ast.Node) bool {
			if n != nil && c.waits[n] != "" {
				for key, h := range held {
					if h.deferred && !c.unlocksFirst(n) {
						h.waits = append(h.waits, n)
						c.report(key, h)
					}
				}
			}
			return true
		})
		return
	}
	ast.Inspect(s, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.BlockStmt:
			c.branch(n.List, held)
			return false
		case *ast.CaseClause:
			c.branch(n.Body, held)
			return false
		case *ast.CommClause:
			c.branch(n.Body, held)
			return false
		}
		if n != nil && c.waits[n] != "" && !c.unlocksFirst(n) {
			c.locked = c.locked || len(held) > 0
			for key, h := range held {
				h.waits = append(h.waits, n)
				if h.deferred {
					c.report(key, h)
				}
			}
		}
		return true
	})
}

// branch checks statements that may not run. Mutexes that they could leave unlocked are
// no longer known to be held.
func (c *lockCheck) branch(list []ast.Stmt, held map[lockKey]*heldLock) {
	inside := maps.Clone(held)
	c.list(list, inside)
	if alwaysReturns(list) {
		return
	}
	for key := range held {
		if inside[key] == nil {
			delete(held, key)
		}
	}
}

// report reports each wait once, even if several mutexes are held.
func (c *lockCheck) report(key lockKey, h *heldLock) {
	for _, n := range h.waits {
		if what := c.waits[n]; what != "" && !c.probe {
			c.l.errorf(n, "%s waits while %s is locked; unlock it first, or use a channel with room for one value as the lock", what, key.expr)
			delete(c.waits, n)
		}
	}
	h.waits = nil
}

// lockCall reports whether e locks or unlocks a mutex.
func (c *lockCheck) lockCall(e ast.Expr) (key lockKey, locks, ok bool) {
	call, _ := ast.Unparen(e).(*ast.CallExpr)
	if call == nil {
		return key, false, false
	}
	sel, _ := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	fn := calledFunc(c.l.info, call)
	if sel == nil || fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "sync" {
		return key, false, false
	}
	if recv := recvNamed(fn); recv == nil || recv.Obj().Name() != "Mutex" && recv.Obj().Name() != "RWMutex" {
		return key, false, false
	}
	root := sel.X
	for {
		x, ok := ast.Unparen(root).(*ast.SelectorExpr)
		if !ok {
			break
		}
		root = x.X
	}
	if id, ok := ast.Unparen(root).(*ast.Ident); ok {
		key.root = c.l.info.ObjectOf(id)
	}
	key.expr = types.ExprString(sel.X)
	switch fn.Name() {
	case "Lock":
		return key, true, true
	case "Unlock":
		return key, false, true
	case "RLock", "RUnlock":
		key.read = true
		return key, fn.Name() == "RLock", true
	}
	return key, false, false
}

// unlocksFirst reports whether n calls a function of this package that unlocks a mutex
// that it did not lock, so it could do that before it waits.
func (c *lockCheck) unlocksFirst(n ast.Node) bool {
	call, ok := n.(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := calledFunc(c.l.info, call)
	if fn == nil || fn.Pkg() != c.l.src.types {
		return false
	}
	found, unlocks := false, false
	for _, f := range c.l.src.files {
		for _, d := range f.Decls {
			d, ok := d.(*ast.FuncDecl)
			if !ok || d.Body == nil || c.l.info.Defs[d.Name] != fn.Origin() {
				continue
			}
			ast.Inspect(d.Body, func(n ast.Node) bool {
				if _, ok := n.(*ast.DeferStmt); ok || found {
					return false
				}
				if e, ok := n.(ast.Expr); ok {
					if _, locks, ok := c.lockCall(e); ok {
						found, unlocks = true, !locks
					}
				}
				return true
			})
		}
	}
	return unlocks
}
