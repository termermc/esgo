package compiler

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/ast/astutil"
)

// Code that constants rule out is removed from the syntax tree right after type
// checking. Nothing after that sees it, so it cannot make a function async, use a
// function that is not supported, or keep other code in the output.

// folder removes unreachable code from a package.
type folder struct {
	info    *types.Info
	marks   map[ast.Stmt]*forbidden
	changed bool
	removed []span
	exprs   map[ast.Expr]ast.Expr // what replaced expressions
}

// span is a part of the source code.
type span struct{ from, to token.Pos }

// fold removes unreachable code from a file, and reports whether there was any. The
// file cannot be type-checked again after that, since variables could be unused.
func (s *source) fold(f *ast.File) bool {
	d := &folder{info: s.info, marks: s.marks}
	d.foldExprs(f)
	for _, init := range s.info.InitOrder {
		for d.exprs[init.Rhs] != nil {
			init.Rhs = d.exprs[init.Rhs]
		}
	}
	var stack []ast.Node
	ast.Inspect(f, func(n ast.Node) bool {
		if n != nil {
			stack = append(stack, n)
			return true
		}
		n = stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		switch n := n.(type) {
		case *ast.BlockStmt:
			n.List = d.list(n.List)
		case *ast.CaseClause:
			n.Body = d.list(n.Body)
		case *ast.CommClause:
			n.Body = d.list(n.Body)
		case *ast.LabeledStmt:
			if list, ok := d.stmt(n.Stmt); ok {
				n.Stmt = blockAt(n.Stmt, list)
			}
		case *ast.IfStmt:
			if n.Else == nil {
				break
			}
			if list, ok := d.stmt(n.Else); ok && len(list) == 0 {
				n.Else = nil
			} else if ok {
				n.Else = blockAt(n.Else, list)
			}
		}
		return true
	})
	s.removed = append(s.removed, d.removed...)
	return d.changed
}

func blockAt(at ast.Node, list []ast.Stmt) *ast.BlockStmt {
	return &ast.BlockStmt{Lbrace: at.Pos(), List: list, Rbrace: at.End() - 1}
}

// remove notes that a node is not part of the program anymore.
func (d *folder) remove(n ast.Node) {
	d.changed = true
	ast.Inspect(n, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			delete(d.info.Uses, id)
			delete(d.info.Defs, id)
		}
		return true
	})
}

// foldExprs simplifies && and || with a constant on one side. If both sides are
// constant, so is the whole expression, and there is nothing to do.
func (d *folder) foldExprs(f *ast.File) {
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		if b, ok := n.(*ast.BinaryExpr); ok && (b.Op == token.LAND || b.Op == token.LOR) && d.info.Types[b].Value == nil {
			found = found || d.info.Types[b.X].Value != nil || d.info.Types[b.Y].Value != nil
		}
		return !found
	})
	if !found {
		return // the rest is slower
	}
	d.exprs = map[ast.Expr]ast.Expr{}
	setValue := func(e ast.Expr, v constant.Value) {
		tv := d.info.Types[e]
		tv.Value = v
		d.info.Types[e] = tv
	}
	astutil.Apply(f, nil, func(c *astutil.Cursor) bool {
		switch e := c.Node().(type) {
		case *ast.ParenExpr:
			if v := d.info.Types[e.X].Value; v != nil && d.info.Types[e].Value == nil {
				setValue(e, v)
			}
		case *ast.UnaryExpr:
			if v := d.info.Types[e.X].Value; e.Op == token.NOT && v != nil && d.info.Types[e].Value == nil {
				setValue(e, constant.UnaryOp(token.NOT, v, 0))
			}
		case *ast.BinaryExpr:
			if e.Op != token.LAND && e.Op != token.LOR || d.info.Types[e].Value != nil {
				break
			}
			// The value that decides the result, whatever the other side is.
			decides := e.Op == token.LOR
			keep, drop := e.X, e.Y
			if x := d.info.Types[e.X].Value; x != nil {
				if constant.BoolVal(x) != decides {
					keep, drop = e.Y, e.X
				}
			} else if y := d.info.Types[e.Y].Value; y == nil {
				break
			} else if constant.BoolVal(y) == decides {
				if !d.harmless(e.X) {
					break
				}
				keep, drop = e.Y, e.X
			}
			d.remove(drop)
			d.exprs[e] = keep
			c.Replace(keep)
		}
		return true
	})
}

// harmless reports whether evaluating a condition does nothing, and cannot panic.
func (d *folder) harmless(e ast.Expr) bool {
	if d.info.Types[e].Value != nil {
		return true
	}
	switch e := e.(type) {
	case *ast.Ident:
		return true
	case *ast.ParenExpr:
		return d.harmless(e.X)
	case *ast.UnaryExpr:
		return e.Op == token.NOT && d.harmless(e.X)
	case *ast.BinaryExpr:
		switch e.Op {
		case token.LAND, token.LOR:
		case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
			// Comparing interfaces can panic.
			if _, ok := d.info.TypeOf(e.X).Underlying().(*types.Basic); !ok {
				return false
			}
			if _, ok := d.info.TypeOf(e.Y).Underlying().(*types.Basic); !ok {
				return false
			}
		default:
			return false
		}
		return d.harmless(e.X) && d.harmless(e.Y)
	}
	return false
}

// known returns the value of a condition, if it is always the same. The condition
// must still be evaluated unless it is a constant.
func (d *folder) known(e ast.Expr) (value, ok bool) {
	if v := d.info.Types[e].Value; v != nil {
		return constant.BoolVal(v), true
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return d.known(e.X)
	case *ast.UnaryExpr:
		if e.Op == token.NOT {
			value, ok = d.known(e.X)
			return !value, ok
		}
	case *ast.BinaryExpr:
		if e.Op != token.LAND && e.Op != token.LOR {
			return false, false
		}
		decides := e.Op == token.LOR
		x, okX := d.known(e.X)
		y, okY := d.known(e.Y)
		if okX && x == decides || okY && y == decides {
			return decides, true
		}
		return !decides, okX && okY
	}
	return false, false
}

// list removes unreachable statements from a list. The statements in them have been
// handled already.
func (d *folder) list(list []ast.Stmt) []ast.Stmt {
	out := list
	copied := false
	for i, s := range list {
		if with, ok := d.stmt(s); ok {
			if !copied {
				out = append([]ast.Stmt{}, list[:i]...)
				copied = true
			}
			out = append(out, with...)
		} else if copied {
			out = append(out, s)
		}
	}
	for i, s := range out {
		if i < len(out)-1 && d.ends(s) {
			for _, s := range out[i+1:] {
				d.remove(s)
			}
			return out[:i+1]
		}
	}
	return out
}

// ends reports whether the statement after s can never run.
func (d *folder) ends(s ast.Stmt) bool {
	switch s := s.(type) {
	case *ast.ReturnStmt, *ast.BranchStmt:
		return true
	case *ast.BlockStmt:
		return len(s.List) > 0 && d.ends(s.List[len(s.List)-1])
	case *ast.IfStmt:
		return s.Else != nil && d.ends(s.Body) && d.ends(s.Else)
	case *ast.ExprStmt:
		if call, ok := ast.Unparen(s.X).(*ast.CallExpr); ok {
			if id, ok := ast.Unparen(call.Fun).(*ast.Ident); ok && id.Name == "panic" {
				_, ok = d.info.Uses[id].(*types.Builtin)
				return ok
			}
		}
	}
	return false
}

// stmt returns what replaces a statement, if anything does. Its variables can have
// the same names as others in the list it is added to, which are renamed later.
func (d *folder) stmt(s ast.Stmt) ([]ast.Stmt, bool) {
	switch s := s.(type) {
	case *ast.IfStmt:
		return d.ifStmt(s)
	case *ast.ForStmt:
		if s.Cond == nil {
			return nil, false
		}
		if v := d.info.Types[s.Cond].Value; v == nil || constant.BoolVal(v) {
			return nil, false
		}
		d.remove(s.Cond)
		d.remove(s.Body)
		if s.Post != nil {
			d.remove(s.Post)
		}
		return d.replace(s, s.Init, nil), true
	case *ast.SwitchStmt:
		return d.switchStmt(s)
	}
	return nil, false
}

// replace returns the statements that replace s, and notes which lines are gone, so
// that they do not become blank lines.
func (d *folder) replace(s, init ast.Stmt, list []ast.Stmt) []ast.Stmt {
	d.changed = true
	var out []ast.Stmt
	if init != nil {
		out = append(out, init)
	}
	out = append(out, list...)
	d.moveMark(s, out)
	at := s.Pos()
	for i, s := range out {
		if i == 0 || i == 1 && init != nil {
			d.removed = append(d.removed, span{at, s.Pos()})
		}
		at = s.End()
	}
	d.removed = append(d.removed, span{at, s.End()})
	return out
}

// moveMark keeps the //js:forbid comment of a statement that list replaces.
func (d *folder) moveMark(s ast.Stmt, list []ast.Stmt) {
	if why := d.marks[s]; why != nil && len(list) > 0 && d.marks[list[0]] == nil {
		d.marks[list[0]] = why
	}
}

func (d *folder) ifStmt(s *ast.IfStmt) ([]ast.Stmt, bool) {
	value, ok := d.known(s.Cond)
	if !ok {
		return nil, false
	}
	if d.info.Types[s.Cond].Value == nil {
		// Only what the condition does is needed.
		if value && s.Else != nil {
			d.remove(s.Else)
			s.Else = nil
		} else if !value && len(s.Body.List) > 0 {
			d.remove(s.Body)
			s.Body = &ast.BlockStmt{Lbrace: s.Body.Lbrace, Rbrace: s.Body.Rbrace}
		}
		return nil, false
	}
	d.remove(s.Cond)
	var live []ast.Stmt
	if value {
		live = s.Body.List
		if s.Else != nil {
			d.remove(s.Else)
		}
	} else {
		d.remove(s.Body)
		switch e := s.Else.(type) {
		case *ast.BlockStmt:
			live = e.List
		case *ast.IfStmt:
			live = []ast.Stmt{e}
		}
	}
	return d.replace(s, s.Init, live), true
}

// switchStmt removes the cases of a switch that cannot match. If it is known which
// one does, its body replaces the switch.
func (d *folder) switchStmt(s *ast.SwitchStmt) ([]ast.Stmt, bool) {
	tag := constant.MakeBool(true)
	if s.Tag != nil {
		if tag = d.info.Types[s.Tag].Value; tag == nil {
			return nil, false
		}
	}
	clauses := make([]*ast.CaseClause, len(s.Body.List))
	live := make([]bool, len(clauses))
	def, match := -1, -1
	certain := true // nothing before this could match
	for i, c := range s.Body.List {
		c := c.(*ast.CaseClause)
		clauses[i] = c
		if c.List == nil {
			def = i
			continue
		}
		for _, e := range c.List {
			if match >= 0 {
				break
			}
			v := d.info.Types[e].Value
			if v == nil {
				live[i], certain = true, false
			} else if constant.Compare(tag, token.EQL, v) {
				live[i], match = true, i
			}
		}
	}
	if match < 0 && def >= 0 {
		live[def], match = true, def
	}
	for i := range clauses {
		if i > 0 && live[i-1] && fallsInto(clauses[i-1]) {
			live[i] = true
		}
	}
	var kept []ast.Stmt
	for i, c := range clauses {
		if live[i] {
			kept = append(kept, c)
		} else {
			d.remove(c)
		}
	}
	if certain {
		var body []ast.Stmt
		breaks := false
		for _, c := range kept {
			list := c.(*ast.CaseClause).Body
			if n := len(list); n > 0 {
				// It does not matter if the last statement leaves the switch.
				if b, ok := list[n-1].(*ast.BranchStmt); ok && (b.Tok == token.FALLTHROUGH || b.Tok == token.BREAK && b.Label == nil) {
					list = list[:n-1]
				}
			}
			breaks = breaks || breaksOut(list)
			d.moveMark(c, list)
			body = append(body, list...)
		}
		if !breaks {
			if s.Tag != nil {
				d.remove(s.Tag)
			}
			return d.replace(s, s.Init, body), true
		}
	}
	s.Body.List = kept
	return nil, false
}

// fallsInto reports whether a clause ends with a fallthrough.
func fallsInto(c *ast.CaseClause) bool {
	if len(c.Body) == 0 {
		return false
	}
	b, ok := c.Body[len(c.Body)-1].(*ast.BranchStmt)
	return ok && b.Tok == token.FALLTHROUGH
}
