package compiler

import (
	"strconv"

	"pkg.termer.net/esgo/compiler/internal/js"
)

// namer gives local variables their final names. JavaScript differs from Go in
// that a name is reserved in its whole block, even before its declaration, so
// some variables that shadow another need a different name.
type namer struct {
	// outer returns the module-level names that a node refers to.
	outer func(n any) []string
}

// scope names the variables declared by params and by the statements of a block.
// inside holds expressions that are also evaluated in the scope.
func (nm *namer) scope(locals []*Local, body []Stmt, inside ...any) {
	locals = append(append([]*Local{}, locals...), declared(body)...)
	all := append([]any{body}, inside...)

	own := map[*Local]bool{}
	for _, l := range locals {
		own[l] = true
	}
	nested := map[*Local]bool{}
	taken := map[string]bool{}
	var refs []*Local
	for _, n := range all {
		walk(n, func(n any) bool {
			for _, l := range declaredBy(n) {
				nested[l] = true
			}
			if ref, ok := n.(*LocalRef); ok {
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
func declared(body []Stmt) []*Local {
	var out []*Local
	for _, s := range body {
		if lab, ok := s.(*Labeled); ok {
			s = lab.Body
		}
		switch s := s.(type) {
		case *Declare:
			out = append(out, s.Locals...)
		case *Destructure:
			for _, l := range s.Locals {
				if l != nil {
					out = append(out, l)
				}
			}
		case *DeferScope:
			out = append(out, s.Defers, s.State)
		}
	}
	return out
}

// declaredBy returns the variables that a node declares, in any scope.
func declaredBy(n any) []*Local {
	switch n := n.(type) {
	case *Declare:
		return n.Locals
	case *Destructure:
		return n.Locals
	case *ForOf:
		return n.Locals
	case *Func:
		return n.Params
	case *DeferScope:
		return []*Local{n.Defers, n.State}
	}
	return nil
}

// nested names the variables in the scopes directly inside n.
func (nm *namer) nested(n any) {
	walk(n, func(n any) bool {
		switch n := n.(type) {
		case *Func:
			nm.scope(n.Params, n.Body)
			return false
		case *If:
			nm.nested(n.Cond)
			nm.scope(nil, n.Then)
			nm.scope(nil, n.Else)
			return false
		case *For:
			var init []Stmt
			if n.Init != nil {
				init = []Stmt{n.Init}
			}
			nm.scopeLoop(declared(init), n.Body, n.Init, n.Cond, n.Post)
			return false
		case *ForOf:
			nm.scopeLoop(n.Locals, n.Body, n.X)
			return false
		case *Switch:
			nm.nested(n.Tag)
			for _, c := range n.Cases {
				for _, v := range c.Values {
					nm.nested(v)
				}
				nm.scope(nil, c.Body)
			}
			return false
		case *Block:
			nm.scope(nil, n.Body)
			return false
		case *TryFinally:
			nm.scope(nil, n.Body)
			nm.scope(nil, n.Finally)
			return false
		case *DeferScope:
			nm.scope(nil, n.Body)
			return false
		}
		return true
	})
}

// scopeLoop names loop variables, then the loop's body, which is its own scope.
func (nm *namer) scopeLoop(locals []*Local, body []Stmt, head ...any) {
	nm.scope(locals, []Stmt{&Block{body}}, head...)
}
