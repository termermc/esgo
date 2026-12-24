package compiler

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

// Declarations and statements with a //js:forbid comment must not be in the output.
// What pruning keeps says which declarations are. What those use is found in the Go
// source, since inlining and computing constants could hide it.

// forbidden is a //js:forbid comment.
type forbidden struct{ reason string }

const forbidPrefix = "//js:forbid"

// forbidIn returns the //js:forbid comment in the groups, if there is one.
func forbidIn(used map[*ast.Comment]bool, groups ...*ast.CommentGroup) *forbidden {
	var out *forbidden
	for _, g := range groups {
		if g == nil {
			continue
		}
		for _, c := range g.List {
			if name, reason, _ := strings.Cut(c.Text, " "); name == forbidPrefix {
				used[c] = true
				if out == nil {
					out = &forbidden{strings.TrimSpace(reason)}
				}
			}
		}
	}
	return out
}

// collectForbidden reads the //js:forbid comments of a file.
func (l *loader) collectForbidden(s *source, f *ast.File, used map[*ast.Comment]bool) {
	add := func(key string, groups ...*ast.CommentGroup) {
		if x := forbidIn(used, groups...); x != nil {
			s.forbidden[key] = x
		}
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if fn, ok := s.info.Defs[d.Name].(*types.Func); ok {
				add(s.funcDeclKey(d, fn), d.Doc)
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					add(s.path+"."+spec.Name.Name, spec.Doc, spec.Comment, d.Doc)
				case *ast.ValueSpec:
					for _, name := range spec.Names {
						add(s.valueKey(name), spec.Doc, spec.Comment, d.Doc)
					}
				}
			}
		}
	}

	// Other comments are for a statement: the one before it on the same line, or the
	// one on the next line.
	type comment struct {
		*ast.Comment
		line, next int
	}
	var rest []comment
	line := func(pos token.Pos) int { return l.fset.Position(pos).Line }
	for _, g := range f.Comments {
		for _, c := range g.List {
			if name, _, _ := strings.Cut(c.Text, " "); name == forbidPrefix && !used[c] {
				rest = append(rest, comment{c, line(c.Pos()), line(g.End()) + 1})
			}
		}
	}
	if len(rest) == 0 {
		return
	}
	mark := func(list []ast.Stmt) {
		for _, c := range rest {
			var found ast.Stmt
			for _, s := range list {
				before := s.Pos() < c.Pos() && (line(s.Pos()) == c.line || s.End() <= c.Pos() && line(s.End()) == c.line)
				if before || found == nil && s.Pos() > c.Pos() && line(s.Pos()) == c.next {
					found = s
				}
			}
			if found != nil && !used[c.Comment] {
				s.marks[found] = forbidIn(used, &ast.CommentGroup{List: []*ast.Comment{c.Comment}})
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BlockStmt:
			mark(n.List)
		case *ast.CaseClause:
			mark(n.Body)
		case *ast.CommClause:
			mark(n.Body)
		}
		return true
	})
}

// funcDeclKey is like funcKey, but different for each init function.
func (s *source) funcDeclKey(d *ast.FuncDecl, fn *types.Func) string {
	if d.Recv == nil && d.Name.Name == "init" {
		return fmt.Sprint(s.path, ".init", d.Pos())
	}
	return funcKey(fn)
}

// valueKey identifies a package variable or constant.
func (s *source) valueKey(name *ast.Ident) string {
	if name.Name == "_" {
		return fmt.Sprint(s.path, "._", name.Pos())
	}
	return s.path + "." + name.Name
}

// sourceDecl is what matters about a declaration in the source.
type sourceDecl struct {
	src    *source
	key    string
	name   string
	pos    token.Pos
	init   token.Pos // of the initializer of a variable
	method bool
	always bool // an init function
	uses   []mention
	marks  []mention // statements that are forbidden
}

// mention is where a declaration refers to another, or a forbidden statement.
type mention struct {
	key string
	pos token.Pos
	why *forbidden
}

// sourceDecls returns the declarations of a package, in source order.
func (s *source) sourceDecls() []*sourceDecl {
	if s.srcDecls != nil {
		return s.srcDecls
	}
	s.srcDecls = []*sourceDecl{}
	add := func(key, name string, pos token.Pos, nodes ...ast.Node) *sourceDecl {
		if s.name != "main" {
			name = s.name + "." + name
		}
		d := &sourceDecl{src: s, key: key, name: name, pos: pos}
		seen := map[string]bool{}
		for _, n := range nodes {
			ast.Inspect(n, func(n ast.Node) bool {
				if stmt, ok := n.(ast.Stmt); ok {
					if why := s.marks[stmt]; why != nil {
						d.marks = append(d.marks, mention{pos: stmt.Pos(), why: why})
					}
				}
				id, ok := n.(*ast.Ident)
				if !ok {
					return true
				}
				if key := objectKey(s.info.Uses[id]); key != "" && !seen[key] {
					seen[key] = true
					d.uses = append(d.uses, mention{key: key, pos: id.Pos()})
				}
				return true
			})
		}
		s.srcDecls = append(s.srcDecls, d)
		return d
	}
	for _, f := range s.files {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				fn, ok := s.info.Defs[d.Name].(*types.Func)
				if !ok {
					continue
				}
				out := add(s.funcDeclKey(d, fn), displayName(s, fn), d.Name.Pos(), d)
				out.method = d.Recv != nil
				out.always = d.Recv == nil && d.Name.Name == "init"
			case *ast.GenDecl:
				var last *ast.ValueSpec // constants can repeat the one before
				for _, spec := range d.Specs {
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						add(s.path+"."+spec.Name.Name, spec.Name.Name, spec.Name.Pos(), spec)
					case *ast.ValueSpec:
						from := spec
						if d.Tok == token.CONST && spec.Type == nil && len(spec.Values) == 0 && last != nil {
							from = last
						}
						last = from
						for i, name := range spec.Names {
							var nodes []ast.Node
							if from.Type != nil {
								nodes = append(nodes, from.Type)
							}
							var init token.Pos
							if len(from.Values) == len(spec.Names) {
								nodes = append(nodes, from.Values[i])
								init = from.Values[i].Pos()
							} else if len(from.Values) > 0 {
								nodes = append(nodes, from.Values[0])
								init = from.Values[0].Pos()
							}
							add(s.valueKey(name), name.Name, name.Pos(), nodes...).init = init
						}
					}
				}
			}
		}
	}
	return s.srcDecls
}

// objectKey identifies a package-level declaration or method. It is empty for other
// objects.
func objectKey(obj types.Object) string {
	if obj == nil || obj.Pkg() == nil {
		return ""
	}
	if fn, ok := obj.(*types.Func); ok {
		return funcKey(fn)
	}
	if obj.Parent() != obj.Pkg().Scope() {
		return ""
	}
	return obj.Pkg().Path() + "." + obj.Name()
}

// hasForbidden reports whether the program has a //js:forbid comment.
func (p *program) hasForbidden() bool {
	return slices.ContainsFunc(p.lowered, func(pkg *loweredPkg) bool { return len(pkg.forbidden)+len(pkg.marks) > 0 })
}

// checkForbidden reports what is in the output of a production build, but has a
// //js:forbid comment.
func (pr *pruner) checkForbidden() {
	decls := map[string]*sourceDecl{}
	inits := map[token.Pos]*sourceDecl{}
	root := map[*sourceDecl]bool{}
	var all []*sourceDecl
	for _, pkg := range pr.lowered {
		if pkg.std {
			continue
		}
		for _, d := range pkg.sourceDecls() {
			decls[d.key] = d
			if d.init.IsValid() {
				inits[d.init] = d
			}
			root[d] = d.always && d.src.external == ""
			all = append(all, d)
		}
	}
	find := func(d *ir.Decl) []*sourceDecl {
		var out []*sourceDecl
		for _, sym := range append(slices.Clone(d.Names), d.Sym) {
			if sym != nil {
				if x := decls[sym.Pkg+"."+sym.Name]; x != nil {
					out = append(out, x)
				}
			}
		}
		if x := inits[d.Pos]; len(out) == 0 && x != nil {
			out = append(out, x)
		}
		return out
	}

	for _, d := range pr.roots {
		for _, x := range find(d) {
			root[x] = true
		}
	}

	// Search breadth-first, to explain each problem with the shortest path.
	type step struct {
		from *sourceDecl
		at   token.Pos
	}
	reached := map[*sourceDecl]step{}
	reported := map[*forbidden]bool{}
	var queue []*sourceDecl
	report := func(what string, why *forbidden, at token.Pos, d *sourceDecl) {
		if reported[why] {
			return
		}
		reported[why] = true
		msg := what + " must not be in the output"
		if why.reason != "" {
			msg += ": " + why.reason
		}
		var path []string
		for d != nil {
			path = append(path, d.name)
			from := reached[d].from
			if from == nil && d.method && !root[d] {
				path[len(path)-1] += " (called through an interface)"
			}
			d = from
		}
		if len(path) > 1 || what == "this" || strings.HasSuffix(path[0], ")") {
			slices.Reverse(path)
			msg += "\n  " + strings.Join(path, " → ")
		}
		pr.errorf(at, "%s", msg)
	}
	visit := func(d *sourceDecl, s step) {
		if _, ok := reached[d]; ok {
			return
		}
		reached[d] = s
		if why := d.src.forbidden[d.key]; why != nil {
			report(d.name, why, s.at, d)
			return
		}
		if d.src.external == "" {
			queue = append(queue, d)
		}
	}
	search := func() {
		for len(queue) > 0 {
			d := queue[0]
			queue = queue[1:]
			for _, m := range d.marks {
				report("this", m.why, m.pos, d)
			}
			for _, u := range d.uses {
				if to := decls[u.key]; to != nil {
					visit(to, step{d, u.pos})
				}
			}
		}
	}
	var live []*sourceDecl
	for _, pkg := range pr.lowered {
		for _, d := range pkg.decls {
			if pr.live[d] {
				live = append(live, find(d)...)
			}
		}
	}
	slices.SortStableFunc(live, func(a, b *sourceDecl) int { return cmp.Compare(a.pos, b.pos) })
	for _, d := range all {
		if root[d] {
			visit(d, step{at: d.pos})
		}
	}
	search()
	// The rest is only used through interfaces.
	for _, methods := range []bool{true, false} {
		for _, d := range live {
			if d.method == methods {
				visit(d, step{at: d.pos})
				search()
			}
		}
	}
}
