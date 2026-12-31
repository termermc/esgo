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

	// min leaves out everything that is not needed. pending is set if a statement
	// still needs its semicolon, and word if a space may be needed after a word.
	min, pending, word bool
	sign               byte // an operator that must not touch another one like it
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

// PrintMin is like Print, but the output is as short as possible.
func PrintMin(stmts []Stmt) (string, []Mark) {
	p := printer{min: true}
	p.stmts(stmts)
	if p.pending {
		p.raw("\n")
	}
	return p.String(), p.marks
}

// stmts prints statements in the short form, joining declarations.
func (p *printer) stmts(list []Stmt) {
	kind := ""
	for _, s := range list {
		if _, ok := s.(Blank); ok {
			continue
		}
		if len(p.marks) > 0 && p.inside == 0 && p.depth == 0 {
			p.mark(NoSource, "")
		}
		if d, ok := s.(VarDecl); ok {
			if kind == "let" && p.pending {
				p.pending = false
				p.raw(",")
				p.decls(d)
				p.pending = true
				continue
			}
			kind = "let"
		} else {
			kind = ""
		}
		p.stmt(s)
	}
}

func (p *printer) decls(s VarDecl) {
	for i, d := range s.Decls {
		if i > 0 {
			p.ws(",")
			p.sp()
		}
		p.expr(d.Target, precSpread)
		if d.Init != nil {
			p.assign("=")
			p.expr(d.Init, precAssign)
		}
	}
}

func (p *printer) assign(op string) {
	p.sp()
	p.ws(op)
	p.sp()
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
	if p.min {
		if s == "" {
			return
		}
		c := s[0]
		between := ""
		switch {
		case p.pending && c != '}':
			between = ";"
		case p.word && isWordByte(c), p.sign != 0 && c == p.sign:
			between = " "
		}
		if between != "" {
			if n := len(p.marks); n > 0 && p.marks[n-1].Line == p.line && p.marks[n-1].Col == p.col {
				p.marks[n-1].Col++ // it is about what comes next
			}
			p.raw(between)
		}
		p.pending, p.word, p.sign = false, false, 0
	}
	p.raw(s)
}

func isWordByte(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80 || c == '\\'
}

// sp prints a space that only makes the output easier to read.
func (p *printer) sp() {
	if !p.min {
		p.raw(" ")
	}
}

// kw prints a word that needs a space before another word.
func (p *printer) kw(s string) {
	p.ws(s)
	if p.min {
		p.word = true
	} else {
		p.raw(" ")
	}
}

// op prints an infix operator.
func (p *printer) op(s string) {
	if !p.min {
		p.raw(" " + s + " ")
		return
	}
	if isWordByte(s[0]) {
		if text := p.String(); text != "" && isWordByte(text[len(text)-1]) {
			p.raw(" ")
		}
		p.kw(s)
		return
	}
	p.ws(s)
	if s == "+" || s == "-" {
		p.sign = s[0]
	}
}

func (p *printer) raw(s string) {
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
	if p.min {
		return
	}
	p.ws("\n")
	p.ws(strings.Repeat("\t", p.depth))
}

func (p *printer) expr(e Expr, min int) {
	if p.min {
		e = shorten(e)
	}
	if e.prec() < min {
		p.ws("(")
		defer p.ws(")")
	}
	fun := p.fun
	p.fun = 0
	switch e := e.(type) {
	case Ident:
		p.mark(e.At, e.Orig)
		if p.min && e.Name == "undefined" && min <= precUnary {
			p.ws("void 0")
			break
		}
		p.ws(e.Name)
	case Lit:
		p.ws(p.lit(e.Text, min))
	case Str:
		p.ws(p.quote(e.Value))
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
			p.ws("?.[" + p.quote(e.Name) + "]")
		default:
			p.ws("[" + p.quote(e.Name) + "]")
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
			p.kw("new")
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
		if p.min && e.New && len(e.Args.Items) == 0 && min < precCall {
			return
		}
		p.ws("(")
		p.list(e.Args)
		p.ws(")")
	case Unary:
		p.mark(e.At, "")
		if len(e.Op) > 1 {
			p.kw(e.Op)
		} else {
			p.ws(e.Op)
			if s := leadingSign(e.X); s != "" && s == e.Op {
				p.ws(" ")
			}
		}
		p.expr(e.X, precUnary)
	case Binary:
		p.mark(e.At, "")
		left, right := e.prec(), e.prec()+1
		if e.Op == "**" { // groups from the right, and -x ** y is a syntax error
			left, right = precPostfix, precExp
		}
		p.operand(e.Op, e.X, left)
		p.op(e.Op)
		p.operand(e.Op, e.Y, right)
	case Cond:
		p.mark(e.At, "")
		p.expr(e.Test, precCond+1)
		p.assign("?")
		p.expr(e.A, precAssign)
		p.assign(":")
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
			p.kw("async")
		}
		if p.min && len(e.Params) == 1 && !e.Params[0].Rest && e.Params[0].Pattern == nil {
			p.mark(e.Params[0].At, e.Params[0].Orig)
			p.ws(e.Params[0].Name)
		} else {
			p.params(e.Params)
		}
		p.assign("=>")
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
	if p.min {
		l.NL, l.Close = nil, false
	}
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
			p.sp()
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
	if p.min {
		o.NL, o.Close = nil, false
	}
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
			p.sp()
		}
		name := prop.Name
		if name == "__proto__" { // without brackets, it would set the prototype
			name = "[" + p.quote(name) + "]"
		} else if name != "" && !IsIdent(name) {
			name = p.quote(name)
		}
		if s, ok := prop.Value.(Spread); ok {
			p.expr(s, precSpread)
		} else if prop.Accessor {
			p.ws("get " + name + "()")
			p.sp()
			p.body([]Stmt{Return{X: prop.Value}}, true)
			p.ws(",")
			p.sp()
			p.ws("set " + name + "($v)")
			p.sp()
			p.body([]Stmt{Assign{Op: "=", X: prop.Value, Y: Ident{Name: "$v"}}}, true)
		} else if id, ok := prop.Value.(Ident); ok && id.Name == prop.Name {
			p.ws(name)
		} else {
			p.ws(name + ":")
			p.sp()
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
		p.sp()
	}
	p.ws("}")
}

func (p *printer) params(params []Param) {
	p.ws("(")
	for i, param := range params {
		if i > 0 {
			p.ws(",")
			p.sp()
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
	if p.min {
		p.ws("{")
		p.depth++
		p.stmts(stmts)
		p.depth--
		p.pending = false
		p.ws("}")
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
	p.ws(strings.Repeat("\t", p.depth) + "}")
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
		if p.min {
			p.kw("let") // the same length everywhere joins and compresses better
		} else {
			p.kw(s.Kind)
		}
		p.decls(s)
	case Assign:
		p.start(s.X)
		p.assign(s.Op)
		p.expr(s.Y, precAssign)
	case Update:
		p.start(s.X)
		p.ws(s.Op)
	case ExprStmt:
		p.start(s.X)
	case Return:
		if s.X == nil {
			p.ws("return")
		} else {
			p.kw("return")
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
		p.kw("throw")
		p.expr(s.X, precSpread)
	default:
		panic(fmt.Sprintf("js: unexpected simple statement %T", s))
	}
}

// start prints an expression at the start of a statement. The output has no
// semicolons, so one is needed before a line that could continue the last.
func (p *printer) start(e Expr) {
	if p.min {
		if startsWithBrace(e) {
			p.ws("(")
			defer p.ws(")")
		}
		p.expr(e, precSpread)
		return
	}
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
	if p.min {
		p.inline(s)
		p.pending = p.pending || needsSemicolon(s)
		return
	}
	p.ws(strings.Repeat("\t", p.depth))
	p.inline(s)
	p.ws("\n")
}

func needsSemicolon(s Stmt) bool {
	switch s := s.(type) {
	case ExportDecl:
		return s.Decl == nil || needsSemicolon(s.Decl)
	case Import:
		return true
	case Raw:
		return !strings.HasPrefix(s.Text, "function") && !strings.HasPrefix(s.Text, "class") && !strings.HasPrefix(s.Text, "async")
	}
	return simple(s)
}

// branch prints the body of an if or loop.
func (p *printer) branch(stmts []Stmt) {
	if p.min && len(stmts) == 1 && simple(stmts[0]) {
		if _, decl := stmts[0].(VarDecl); !decl {
			p.stmt(stmts[0])
			return
		}
	}
	p.block(stmts)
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
		p.ws("if")
		p.sp()
		p.ws("(")
		p.expr(s.Cond, precSpread)
		p.ws(")")
		p.sp()
		p.branch(s.Then)
		if len(s.Else) > 0 {
			p.sp()
			p.kw("else")
			if elif, ok := s.Else[0].(If); ok && len(s.Else) == 1 {
				p.inline(elif)
			} else {
				p.branch(s.Else)
			}
		}
	case For:
		p.ws("for")
		p.sp()
		p.ws("(")
		p.inFor = true
		if s.Init != nil {
			p.simple(s.Init)
		}
		p.ws(";")
		if s.Cond != nil {
			p.sp()
			p.expr(s.Cond, precSpread)
		}
		p.ws(";")
		if s.Post != nil {
			p.sp()
			p.simple(s.Post)
		}
		p.inFor = false
		p.ws(")")
		p.sp()
		p.branch(s.Body)
	case ForOf:
		p.ws("for")
		p.sp()
		if s.Await {
			if p.min {
				p.raw(" ")
			}
			p.ws("await")
			p.sp()
		}
		p.ws("(")
		p.kw(s.Kind)
		p.expr(s.Target, precSpread)
		p.op("of")
		p.expr(s.X, precAssign)
		p.ws(")")
		p.sp()
		p.branch(s.Body)
	case While:
		p.ws("while")
		p.sp()
		p.ws("(")
		p.expr(s.Cond, precSpread)
		p.ws(")")
		p.sp()
		p.branch(s.Body)
	case Switch:
		if p.min {
			p.ws("switch(")
			p.expr(s.Tag, precSpread)
			p.ws("){")
			for _, c := range s.Cases {
				for _, v := range c.Values {
					p.kw("case")
					p.expr(v, precSpread)
					p.ws(":")
				}
				if len(c.Values) == 0 {
					p.ws("default:")
				}
				if c.Block {
					p.block(c.Body)
				} else {
					p.depth++
					p.stmts(c.Body)
					p.depth--
				}
			}
			p.pending = false
			p.ws("}")
			return
		}
		p.ws("switch (")
		p.expr(s.Tag, precSpread)
		p.ws(") {\n")
		p.depth++
		for _, c := range s.Cases {
			p.ws(strings.Repeat("\t", p.depth))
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
		p.ws(strings.Repeat("\t", p.depth) + "}")
	case Labeled:
		p.ws(s.Label + ":")
		p.sp()
		p.inline(s.Body)
	case Block:
		p.block(s.Body)
	case Try:
		p.ws("try")
		p.sp()
		p.block(s.Body)
		if s.Var != "" {
			p.sp()
			p.ws("catch")
			p.sp()
			p.ws("(" + s.Var + ")")
			p.sp()
			p.block(s.Catch)
		}
		if s.Finally != nil {
			p.sp()
			p.ws("finally")
			p.sp()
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
		p.sp()
		p.body(s.Body, s.OneLine)
	case Class:
		if s.Export {
			p.ws("export ")
		}
		if p.min {
			p.classMin(s)
			return
		}
		p.ws("class " + s.Name + " {\n")
		p.inside++
		defer func() { p.inside-- }()
		p.depth++
		if len(s.Fields) > 0 {
			p.ws(strings.Repeat("\t", p.depth) + "constructor(")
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
			p.ws(strings.Repeat("\t", p.depth))
			if m.Async {
				p.ws("async ")
			}
			p.ws(p.methodName(m.Name))
			p.params(m.Params)
			p.ws(" ")
			p.body(m.Body, true)
			p.ws("\n")
		}
		p.depth--
		p.ws(strings.Repeat("\t", p.depth) + "}")
	case Import:
		switch {
		case s.Namespace != "":
			if p.min {
				p.ws("import*as " + s.Namespace + " from")
			} else {
				p.ws("import * as " + s.Namespace + " from ")
			}
		case len(s.Names) > 0:
			p.ws("import")
			p.sp()
			p.names(s.Names)
			p.sp()
			p.ws("from")
			p.sp()
		default:
			p.ws("import")
			p.sp()
		}
		p.ws(p.quote(s.From))
	case ExportDecl:
		p.ws("export")
		if s.Decl != nil || !p.min {
			p.raw(" ")
		}
		if s.Decl != nil {
			p.inline(s.Decl)
		} else {
			p.names(s.Names)
		}
	case Raw:
		p.ws(s.Text)
	default:
		panic(fmt.Sprintf("js: unexpected statement %T", s))
	}
}

func (p *printer) block(stmts []Stmt) { p.body(stmts, false) }

func (p *printer) names(list []string) {
	if p.min {
		p.ws("{" + strings.Join(list, ",") + "}")
	} else {
		p.ws("{ " + strings.Join(list, ", ") + " }")
	}
}

func (p *printer) classMin(s Class) {
	p.ws("class " + s.Name + "{")
	p.inside++
	defer func() { p.inside-- }()
	if len(s.Fields) > 0 {
		names := make([]string, len(s.Fields))
		for i := range names {
			names[i] = ShortName(i)
		}
		p.ws("constructor(" + strings.Join(names, ",") + "){")
		for i, f := range s.Fields {
			if i > 0 {
				p.ws(";")
			}
			p.ws("this." + f + "=" + names[i])
		}
		p.ws("}")
	}
	for _, m := range s.Methods {
		if m.Async {
			p.kw("async")
		}
		p.ws(p.methodName(m.Name))
		p.params(m.Params)
		p.body(m.Body, true)
	}
	p.ws("}")
}

// methodName returns the name of a method in a class.
func (p *printer) methodName(name string) string {
	if IsIdent(name) {
		return name
	}
	return p.quote(name)
}

// quote returns a string literal, with the quotes that need fewer escapes.
func (p *printer) quote(s string) string {
	q := Quote(s)
	if !p.min || strings.Count(s, `"`) <= strings.Count(s, "'") {
		return q
	}
	q = strings.ReplaceAll(q[1:len(q)-1], `\"`, `"`)
	return "'" + strings.ReplaceAll(q, "'", `\'`) + "'"
}

// lit shortens a literal.
func (p *printer) lit(text string, min int) string {
	if !p.min {
		return text
	}
	switch {
	case text == "true" && min <= precUnary:
		return "!0"
	case text == "false" && min <= precUnary:
		return "!1"
	case strings.HasPrefix(text, "0.") && len(text) > 2:
		return text[1:]
	case strings.HasPrefix(text, "-0.") && len(text) > 3:
		return "-" + text[2:]
	}
	return text
}

const (
	nameStart = "etnrisoaclduhmfpgvybwkxjqzETNRISOACLDUHMFPGVYBWKXJQZ_$"
	nameRest  = nameStart + "0123456789"
)

// ShortName returns the i-th name in a list of all names, shortest first. It can
// be a reserved word.
func ShortName(i int) string {
	name := string(nameStart[i%len(nameStart)])
	for i /= len(nameStart); i > 0; i /= len(nameRest) {
		i--
		name += string(nameRest[i%len(nameRest)])
	}
	return name
}

// IsReserved reports whether a name cannot be used for a variable.
func IsReserved(name string) bool { return reserved[name] }

// shorten replaces !(a == b) with a != b.
func shorten(e Expr) Expr {
	if u, ok := e.(Unary); ok && u.Op == "!" {
		if b, ok := u.X.(Binary); ok {
			switch b.Op {
			case "==", "===":
				b.Op = "!" + b.Op[1:]
				return b
			case "!=", "!==":
				b.Op = "=" + b.Op[1:]
				return b
			}
		}
	}
	return e
}
