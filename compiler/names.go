package compiler

import (
	"strconv"

	"pkg.termer.net/esgo/compiler/internal/ir"
	"pkg.termer.net/esgo/compiler/internal/js"
)

// namer gives local variables their final names. JavaScript differs from Go in
// that a name is reserved in its whole block, even before its declaration, so
// some variables that shadow another need a different name.
type namer struct {
	// short makes names as short as possible.
	short bool
	// outer returns the module-level names that a node refers to.
	outer func(n any) []string
}

// scope names the variables declared by params and by the statements of a block.
// inside holds expressions that are also evaluated in the scope.
func (nm *namer) scope(locals []*ir.Local, body []ir.Stmt, inside ...any) {
	locals = append(append([]*ir.Local{}, locals...), declared(body)...)
	all := append([]any{body}, inside...)

	own := map[*ir.Local]bool{}
	for _, l := range locals {
		own[l] = true
	}
	nested := map[*ir.Local]bool{}
	taken := map[string]bool{}
	if nm.short {
		taken["e"] = true // generated code catches errors as e
	}
	var refs []*ir.Local
	for _, n := range all {
		ir.Walk(n, func(n any) bool {
			for _, l := range declaredBy(n) {
				nested[l] = true
			}
			if ref, ok := n.(*ir.LocalRef); ok {
				refs = append(refs, ref.Local)
			} else {
				for _, name := range nm.outer(n) {
					taken[name] = true
				}
			}
			return true
		})
	}
	for _, l := range refs {
		if !own[l] && !nested[l] && l.JS != "" {
			taken[l.JS] = true
		}
	}
	for _, l := range locals {
		if l == nil {
			continue
		}
		if nm.short {
			l.JS, _ = shortName(taken, 0)
			continue
		}
		base := js.SafeName(l.Name)
		l.JS = base
		for i := 1; taken[l.JS]; i++ {
			l.JS = base + "$" + strconv.Itoa(i)
		}
		taken[l.JS] = true
	}
	for _, n := range all {
		nm.nested(n)
	}
}

// declared returns the variables that belong to a block itself.
func declared(body []ir.Stmt) []*ir.Local {
	var out []*ir.Local
	for _, s := range body {
		if lab, ok := s.(*ir.Labeled); ok {
			s = lab.Body
		}
		switch s := s.(type) {
		case *ir.Declare:
			out = append(out, s.Locals...)
		case *ir.Destructure:
			for _, l := range s.Locals {
				if l != nil {
					out = append(out, l)
				}
			}
		case *ir.DeferScope:
			out = append(out, s.Defers, s.State)
		}
	}
	return out
}

// declaredBy returns the variables that a node declares, in any scope.
func declaredBy(n any) []*ir.Local {
	switch n := n.(type) {
	case *ir.Declare:
		return n.Locals
	case *ir.Destructure:
		return n.Locals
	case *ir.ForOf:
		return n.Locals
	case *ir.Func:
		return n.Params
	case *ir.DeferScope:
		return []*ir.Local{n.Defers, n.State}
	}
	return nil
}

// nested names the variables in the scopes directly inside n.
func (nm *namer) nested(n any) {
	ir.Walk(n, func(n any) bool {
		switch n := n.(type) {
		case *ir.Func:
			nm.scope(n.Params, n.Body)
			return false
		case *ir.If:
			nm.nested(n.Cond)
			nm.scope(nil, n.Then)
			nm.scope(nil, n.Else)
			return false
		case *ir.For:
			var init []ir.Stmt
			if n.Init != nil {
				init = []ir.Stmt{n.Init}
			}
			nm.scopeLoop(declared(init), n.Body, n.Init, n.Cond, n.Post)
			return false
		case *ir.ForOf:
			nm.scopeLoop(n.Locals, n.Body, n.X)
			return false
		case *ir.Switch:
			nm.nested(n.Tag)
			for _, c := range n.Cases {
				for _, v := range c.Values {
					nm.nested(v)
				}
				nm.scope(nil, c.Body)
			}
			return false
		case *ir.Block:
			nm.scope(nil, n.Body)
			return false
		case *ir.TryFinally:
			nm.scope(nil, n.Body)
			nm.scope(nil, n.Finally)
			return false
		case *ir.DeferScope:
			nm.scope(nil, n.Body)
			return false
		}
		return true
	})
}

// scopeLoop names loop variables, then the loop's body, which is its own scope.
func (nm *namer) scopeLoop(locals []*ir.Local, body []ir.Stmt, head ...any) {
	nm.scope(locals, []ir.Stmt{&ir.Block{Body: body}}, head...)
}
