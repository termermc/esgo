package js

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type printer struct {
	inFor bool // in the parentheses of a for loop
	strings.Builder
	depth     int
	line, col int
	marks     []Mark
	fun       int // FunAt of the call whose function is printed next
	funcs     []FuncSpan
	inside    int  // how many functions inside a declaration this is in
	returned  bool // the next expression is returned by the declaration
}

// Mark says where the output from a position in it onwards comes from.
type Mark struct {
	Line, Col int    // in the output, from 0. Columns count UTF-16 units.
	At        int    // in the source, or 0 if it does not come from there
	Name      string // the source's name for what is here, if it is different
}

// Span is where a statement is in the output.
type Span struct {
	Start, End int // offsets in bytes
	Line       int // from 0
	Funcs      []FuncSpan
}

// FuncSpan is where a function literal is in the output.
type FuncSpan struct {
	Start, End int
	Returned   bool // by the function that the statement declares
}

// Print returns the source text of a module, where it comes from, and where each
// statement is.
func Print(stmts []Stmt) (string, []Mark, []Span) {
	var p printer
	spans := make([]Span, len(stmts))
	for i, s := range stmts {
		if len(p.marks) > 0 {
			p.mark(NoSource, "") // unless the statement has a position
		}
		start, line := p.Len(), p.line
		p.funcs = nil
		p.stmt(s)
		spans[i] = Span{start, max(start, p.Len()-1), line, p.funcs}
	}
	return p.String(), p.marks, spans
}

// mark records where what is printed next comes from.
func (p *printer) mark(at int, name string) {
	if at == 0 {
		return
	}
	if at == NoSource {
		at = 0
	}
	if n := len(p.marks); n > 0 && p.marks[n-1].Line == p.line && p.marks[n-1].Col == p.col {
		p.marks[n-1].At = at
		p.marks[n-1].Name = name
		return
	}
	p.marks = append(p.marks, Mark{p.line, p.col, at, name})
}

// Quote returns s as a JavaScript string literal.
func Quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case utf8.RuneError:
			if _, n := utf8.DecodeRuneInString(s[i:]); n == 1 {
				r = utf8.RuneError // invalid UTF-8 has no equivalent
			}
			b.WriteRune(r)
		default:
			if r < 0x20 || r == 0x7f || r == 0x2028 || r == 0x2029 || r == 0xfeff {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// IsIdent reports whether s can be a property name without quotes.
func IsIdent(s string) bool {
	for i, r := range s {
		if !(r == '_' || r == '$' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9' || r >= 0x80) {
			return false
		}
	}
	return s != ""
}

// NoSource is the position of code that does not come from the source.
const NoSource = -1

func (p *printer) ws(s string) {
	p.WriteString(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		p.line += strings.Count(s, "\n")
		p.col = 0
		s = s[i+1:]
	}
	p.col += Width(s)
}

// Width returns the length of s in UTF-16 units.
func Width(s string) int {
	n := len(s)
	for i := range len(s) {
		if b := s[i]; b >= 0xf0 {
			n++ // needs two units
		} else if b&0xc0 == 0x80 {
			n-- // not the first byte of a character
		}
	}
	return n
}

func (p *printer) newline() {
	p.ws("\n")
	p.ws(strings.Repeat("  ", p.depth))
}

func (p *printer) expr(e Expr, min int) {
	if e.prec() < min {
		p.ws("(")
		defer p.ws(")")
	}
	fun := p.fun
	p.fun = 0
	switch e := e.(type) {
	case Ident:
		p.mark(e.At, e.Orig)
		p.ws(e.Name)
	case Lit:
		p.ws(e.Text)
	case Str:
		p.ws(Quote(e.Value))
	case Member:
		p.mark(e.At, "")
		p.callee(e.X)
		if fun != 0 && IsIdent(e.Name) {
			// The name after the dot is what stack traces refer to.
			if e.Optional {
				p.ws("?")
			}
			p.ws(".")
			p.mark(fun, "")
			p.ws(e.Name)
			break
		}
		switch {
		case IsIdent(e.Name) && e.Optional:
			p.ws("?." + e.Name)
		case IsIdent(e.Name):
			p.ws("." + e.Name)
		case e.Optional:
			p.ws("?.[" + Quote(e.Name) + "]")
		default:
			p.ws("[" + Quote(e.Name) + "]")
		}
	case Index:
		p.mark(e.At, "")
		p.callee(e.X)
		p.ws("[")
		p.expr(e.I, precSpread)
		p.ws("]")
	case Call:
		p.mark(e.At, "")
		if e.New {
			p.ws("new ")
			if hasCall(e.Fun) {
				p.ws("(")
				p.expr(e.Fun, precSpread)
				p.ws(")")
			} else {
				p.expr(e.Fun, precCall)
			}
		} else {
			if _, ok := e.Fun.(Member); ok {
				p.fun = e.FunAt
			} else {
				p.mark(e.FunAt, "")
			}
			p.callee(e.Fun)
		}
		p.ws("(")
		p.list(e.Args)
		p.ws(")")
	case Unary:
		p.mark(e.At, "")
		p.ws(e.Op)
		if len(e.Op) > 1 {
			p.ws(" ")
		} else if s := leadingSign(e.X); s != "" && s == e.Op {
			p.ws(" ")
		}
		p.expr(e.X, precUnary)
	case Binary:
		p.mark(e.At, "")
		pr := e.prec()
		p.operand(e.Op, e.X, pr)
		p.ws(" " + e.Op + " ")
		p.operand(e.Op, e.Y, pr+1)
	case Cond:
		p.mark(e.At, "")
		p.expr(e.Test, precCond+1)
		p.ws(" ? ")
		p.expr(e.A, precAssign)
		p.ws(" : ")
		p.expr(e.B, precAssign)
	case Array:
		p.mark(e.At, "")
		p.ws("[")
		p.list(e.List)
		p.ws("]")
	case Object:
		p.mark(e.At, "")
		p.object(e)
	case Spread:
		p.ws("...")
		p.expr(e.X, precAssign)
	case Arrow:
		n := len(p.funcs)
		p.funcs = append(p.funcs, FuncSpan{Start: p.Len(), Returned: p.returned})
		p.returned = false
		p.inside++
		defer func() {
			p.inside--
			p.funcs[n].End = p.Len()
		}()
		p.mark(e.At, "")
		if e.Async {
			p.ws("async ")
		}
		p.params(e.Params)
		p.ws(" => ")
		if e.Expr != nil {
			if startsWithBrace(e.Expr) {
				p.ws("(")
				p.expr(e.Expr, precSpread)
				p.ws(")")
			} else {
				p.expr(e.Expr, precAssign)
			}
		} else {
			p.body(e.Body, e.OneLine)
		}
	default:
		panic(fmt.Sprintf("js: unexpected expression %T", e))
	}
}

// operand prints a side of a binary expression. JavaScript forbids mixing ??
// with || and && without parentheses.
func (p *printer) operand(op string, e Expr, min int) {
	if b, ok := e.(Binary); ok {
		mixed := (op == "??") != (b.Op == "??") &&
			(op == "??" && (b.Op == "||" || b.Op == "&&") || b.Op == "??" && (op == "||" || op == "&&"))
		if mixed {
			min = precPrimary
		}
	}
	p.expr(e, min)
}

// callee prints the left side of a call or member access.
func (p *printer) callee(e Expr) {
	if l, ok := e.(Lit); ok && l.Text != "" && l.Text[0] >= '0' && l.Text[0] <= '9' {
		p.ws("(" + l.Text + ")")
		return
	}
	p.expr(e, precCall)
}

func hasCall(e Expr) bool {
	switch e := e.(type) {
	case Call:
		return !e.New
	case Member:
		return hasCall(e.X)
	case Index:
		return hasCall(e.X)
	}
	return false
}

func leadingSign(e Expr) string {
	switch e := e.(type) {
	case Lit:
		if strings.HasPrefix(e.Text, "-") {
			return "-"
		}
	case Unary:
		return e.Op
	}
	return ""
}

func startsWithBrace(e Expr) bool {
	switch e := e.(type) {
	case Object:
		return true
	case Member:
		return startsWithBrace(e.X)
	case Index:
		return startsWithBrace(e.X)
	case Call:
		return !e.New && startsWithBrace(e.Fun)
	case Binary:
		return startsWithBrace(e.X)
	case Cond:
		return startsWithBrace(e.Test)
	}
	return false
}

func (p *printer) list(l List) {
	indented := false
	for i, item := range l.Items {
		if i > 0 {
			p.ws(",")
		}
		if l.nl(i) {
			if !indented {
				indented = true
				p.depth++
			}
			p.newline()
		} else if i > 0 {
			p.ws(" ")
		}
		if item != nil {
			p.expr(item, precSpread)
		}
	}
	if indented {
		p.depth--
	}
	if l.Close && len(l.Items) > 0 {
		p.ws(",")
		p.newline()
	}
}

func (p *printer) object(o Object) {
	if len(o.Props) == 0 {
		p.ws("{}")
		return
	}
	p.ws("{")
	indented := false
	for i, prop := range o.Props {
		if i > 0 {
			p.ws(",")
		}
		if i < len(o.NL) && o.NL[i] {
			if !indented {
				indented = true
				p.depth++
			}
			p.newline()
		} else {
			p.ws(" ")
		}
		name := prop.Name
		if name != "" && !IsIdent(name) {
			name = Quote(name)
		}
		if s, ok := prop.Value.(Spread); ok {
			p.expr(s, precSpread)
		} else if prop.Accessor {
			p.ws("get " + name + "() { return ")
			p.expr(prop.Value, precSpread)
			p.ws(" }, set " + name + "($v) { ")
			p.expr(prop.Value, precCall)
			p.ws(" = $v }")
		} else if id, ok := prop.Value.(Ident); ok && id.Name == prop.Name {
			p.ws(name)
		} else {
			p.ws(name + ": ")
			p.expr(prop.Value, precAssign)
		}
	}
	if indented {
		p.depth--
	}
	if o.Close {
		p.ws(",")
		p.newline()
	} else {
		p.ws(" ")
	}
	p.ws("}")
}

func (p *printer) params(params []Param) {
	p.ws("(")
	for i, param := range params {
		if i > 0 {
			p.ws(", ")
		}
		if param.Rest {
			p.ws("...")
		}
		p.mark(param.At, param.Orig)
		if param.Pattern != nil {
			p.expr(param.Pattern, precAssign)
		} else {
			p.ws(param.Name)
		}
	}
	p.ws(")")
}

// body prints a braced function body or block.
func (p *printer) body(stmts []Stmt, oneLine bool) {
	if len(stmts) == 0 {
		p.ws("{}")
		return
	}
	if oneLine && len(stmts) == 1 && simple(stmts[0]) {
		p.ws("{ ")
		p.simple(stmts[0])
		p.ws(" }")
		return
	}
	p.ws("{\n")
	p.depth++
	for i, s := range stmts {
		if _, blank := s.(Blank); blank && (i == 0 || i == len(stmts)-1) {
			continue
		}
		p.stmt(s)
	}
	p.depth--
	p.ws(strings.Repeat("  ", p.depth) + "}")
}

func simple(s Stmt) bool {
	switch s.(type) {
	case VarDecl, Assign, Update, ExprStmt, Return, Branch, Throw:
		return true
	}
	return false
}

// simple prints a statement that fits on one line, without its line break.
func (p *printer) simple(s Stmt) {
	switch s := s.(type) {
	case VarDecl:
		p.ws(s.Kind + " ")
		for i, d := range s.Decls {
			if i > 0 {
				p.ws(", ")
			}
			p.expr(d.Target, precSpread)
			if d.Init != nil {
				p.ws(" = ")
				p.expr(d.Init, precAssign)
			}
		}
	case Assign:
		p.start(s.X)
		p.ws(" " + s.Op + " ")
		p.expr(s.Y, precAssign)
	case Update:
		p.start(s.X)
		p.ws(s.Op)
	case ExprStmt:
		p.start(s.X)
	case Return:
		p.ws("return")
		if s.X != nil {
			p.ws(" ")
			_, lit := s.X.(Arrow)
			p.returned = lit && p.inside == 0
			p.expr(s.X, precSpread)
		}
	case Branch:
		p.ws(s.Kind)
		if s.Label != "" {
			p.ws(" " + s.Label)
		}
	case Throw:
		p.ws("throw ")
		p.expr(s.X, precSpread)
	default:
		panic(fmt.Sprintf("js: unexpected simple statement %T", s))
	}
}

// start prints an expression at the start of a statement. The output has no
// semicolons, so one is needed before a line that could continue the last.
func (p *printer) start(e Expr) {
	if startsWithBrace(e) {
		p.ws(";(")
		p.expr(e, precSpread)
		p.ws(")")
		return
	}
	q := &printer{depth: p.depth, inFor: p.inFor}
	q.expr(e, precSpread)
	text := q.String()
	if !p.inFor && text != "" && strings.ContainsRune("([`/+-", rune(text[0])) {
		p.ws(";")
	}
	for _, m := range q.marks {
		if m.Line == 0 {
			m.Col += p.col
		}
		m.Line += p.line
		if n := len(p.marks); n > 0 && p.marks[n-1].Line == m.Line && p.marks[n-1].Col == m.Col {
			p.marks = p.marks[:n-1] // of the statement
		}
		p.marks = append(p.marks, m)
	}
	p.ws(text)
}

func (p *printer) stmt(s Stmt) {
	if _, ok := s.(Blank); ok {
		if !strings.HasSuffix(p.String(), "\n\n") {
			p.ws("\n")
		}
		return
	}
	p.ws(strings.Repeat("  ", p.depth))
	p.inline(s)
	p.ws("\n")
}

// inline prints a statement without its indentation or line break.
func (p *printer) inline(s Stmt) {
	if l, ok := s.(interface{ loc() int }); ok {
		p.mark(l.loc(), "")
	}
	if simple(s) {
		p.simple(s)
		return
	}
	switch s := s.(type) {
	case If:
		p.ws("if (")
		p.expr(s.Cond, precSpread)
		p.ws(") ")
		p.block(s.Then)
		if len(s.Else) > 0 {
			p.ws(" else ")
			if elif, ok := s.Else[0].(If); ok && len(s.Else) == 1 {
				p.inline(elif)
			} else {
				p.block(s.Else)
			}
		}
	case For:
		p.ws("for (")
		p.inFor = true
		if s.Init != nil {
			p.simple(s.Init)
		}
		p.ws(";")
		if s.Cond != nil {
			p.ws(" ")
			p.expr(s.Cond, precSpread)
		}
		p.ws(";")
		if s.Post != nil {
			p.ws(" ")
			p.simple(s.Post)
		}
		p.inFor = false
		p.ws(") ")
		p.block(s.Body)
	case ForOf:
		p.ws("for ")
		if s.Await {
			p.ws("await ")
		}
		p.ws("(" + s.Kind + " ")
		p.expr(s.Target, precSpread)
		p.ws(" of ")
		p.expr(s.X, precAssign)
		p.ws(") ")
		p.block(s.Body)
	case While:
		p.ws("while (")
		p.expr(s.Cond, precSpread)
		p.ws(") ")
		p.block(s.Body)
	case Switch:
		p.ws("switch (")
		p.expr(s.Tag, precSpread)
		p.ws(") {\n")
		p.depth++
		for _, c := range s.Cases {
			p.ws(strings.Repeat("  ", p.depth))
			for i, v := range c.Values {
				if i > 0 {
					p.newline()
				}
				p.ws("case ")
				p.expr(v, precSpread)
				p.ws(":")
			}
			if len(c.Values) == 0 {
				p.ws("default:")
			}
			if c.Block {
				p.ws(" ")
				p.block(c.Body)
				p.ws("\n")
				continue
			}
			p.ws("\n")
			p.depth++
			for _, s := range c.Body {
				p.stmt(s)
			}
			p.depth--
		}
		p.depth--
		p.ws(strings.Repeat("  ", p.depth) + "}")
	case Labeled:
		p.ws(s.Label + ": ")
		p.inline(s.Body)
	case Block:
		p.block(s.Body)
	case Try:
		p.ws("try ")
		p.block(s.Body)
		if s.Var != "" {
			p.ws(" catch (" + s.Var + ") ")
			p.block(s.Catch)
		}
		if s.Finally != nil {
			p.ws(" finally ")
			p.block(s.Finally)
		}
	case Func:
		if s.Export {
			p.ws("export ")
		}
		if s.Async {
			p.ws("async ")
		}
		p.ws("function ")
		p.mark(s.NameAt, s.Orig)
		p.ws(s.Name)
		p.params(s.Params)
		p.ws(" ")
		p.body(s.Body, s.OneLine)
	case Class:
		if s.Export {
			p.ws("export ")
		}
		p.ws("class " + s.Name + " {\n")
		p.inside++
		defer func() { p.inside-- }()
		p.depth++
		if len(s.Fields) > 0 {
			p.ws(strings.Repeat("  ", p.depth) + "constructor(")
			for i, f := range s.Fields {
				if i > 0 {
					p.ws(", ")
				}
				p.ws(SafeName(f))
			}
			p.ws(") { ")
			for i, f := range s.Fields {
				if i > 0 {
					p.ws("; ")
				}
				p.ws("this." + f + " = " + SafeName(f))
			}
			p.ws(" }\n")
		}
		for _, m := range s.Methods {
			p.ws(strings.Repeat("  ", p.depth))
			if m.Async {
				p.ws("async ")
			}
			p.ws(m.Name)
			p.params(m.Params)
			p.ws(" ")
			p.body(m.Body, true)
			p.ws("\n")
		}
		p.depth--
		p.ws(strings.Repeat("  ", p.depth) + "}")
	case Import:
		if s.Namespace != "" {
			p.ws("import * as " + s.Namespace)
		} else {
			p.ws("import { " + strings.Join(s.Names, ", ") + " }")
		}
		p.ws(" from " + Quote(s.From))
	case ExportDecl:
		p.ws("export ")
		if s.Decl != nil {
			p.inline(s.Decl)
		} else {
			p.ws("{ " + strings.Join(s.Names, ", ") + " }")
		}
	case Raw:
		p.ws(s.Text)
	default:
		panic(fmt.Sprintf("js: unexpected statement %T", s))
	}
}

func (p *printer) block(stmts []Stmt) { p.body(stmts, false) }
