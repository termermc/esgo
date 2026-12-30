package compiler

import (
	"strings"

	"pkg.termer.net/esgo/compiler/internal/js"
)

// jsToken is a part of a polyfill's source code.
type jsToken struct {
	text    string
	ident   bool
	newline bool // there is a line break before it
}

// scan splits the source code of a polyfill, which has no template literals.
func scan(src string) []jsToken {
	var out []jsToken
	newline := false
	add := func(n int, ident bool) {
		out = append(out, jsToken{src[:n], ident, newline})
		src, newline = src[n:], false
	}
	quoted := func(end byte) int {
		class := false
		for i := 1; ; i++ {
			switch c := src[i]; {
			case c == '\\':
				i++
			case c == '[':
				class = true
			case c == ']':
				class = false
			case c == end && !(class && end == '/'):
				return i + 1
			}
		}
	}
	word := func(c byte) bool {
		return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
	}
	for src != "" {
		switch c := src[0]; {
		case c == '\n':
			newline = true
			src = src[1:]
		case c == ' ' || c == '\t':
			src = src[1:]
		case strings.HasPrefix(src, "//"):
			_, src, _ = strings.Cut(src, "\n")
			newline = true
		case word(c):
			n := 1
			for n < len(src) && (word(src[n]) || c <= '9' && src[n] == '.') {
				n++
			}
			add(n, c > '9' || c == '$')
		case c == '"':
			add(quoted('"'), false)
		case c == '/' && len(out) > 0 && strings.Contains("(,=", out[len(out)-1].text):
			add(quoted('/'), false)
		default:
			n := 1
			for _, op := range []string{"...", "===", "!==", ">>>", "**", "=>", "?.", "??", "&&", "||", "++", "--", "<=", ">=", "<<", ">>", "+=", "==", "!="} {
				if strings.HasPrefix(src, op) {
					n = len(op)
					break
				}
			}
			add(n, false)
		}
	}
	return out
}

// polyfill returns the source code of a polyfill in its shortest form, with the
// names that the chunk uses.
func (c *chunk) polyfill(p polyfill) string {
	toks := scan(p.src)
	at := func(i int) jsToken {
		if i >= 0 && i < len(toks) {
			return toks[i]
		}
		return jsToken{}
	}
	outer := map[string]string{p.name: c.names["."+p.name]}
	taken := map[string]bool{outer[p.name]: true}
	for _, d := range p.deps {
		outer[d] = c.refer(nil, "", d)
		taken[outer[d]] = true
	}

	// Find variables. Properties can have the same names, in which case they are
	// left alone if that is not clear from what is before them.
	declared, property := map[string]bool{}, map[string]bool{}
	var order []string
	declare := func(name string) {
		if !declared[name] {
			declared[name] = true
			order = append(order, name)
		}
	}
	var open []string // the brackets around a token
	for i, t := range toks {
		inside := ""
		if len(open) > 0 {
			inside = open[len(open)-1]
		}
		prev, next := at(i-1).text, at(i+1).text
		switch {
		case t.text == "{" && i > 1 && (at(i-2).text == "class" || at(i-2).text == "extends"):
			open = append(open, "class")
		case t.text == "(" || t.text == "[" || t.text == "{":
			open = append(open, t.text)
		case t.text == ")" || t.text == "]" || t.text == "}":
			open = open[:len(open)-1]
		case t.ident && inside == "class":
			property[t.text] = true
		case t.ident && inside == "{" && (prev == "{" || prev == ",") && (next == ":" || next == "," || next == "}"):
			property[t.text] = true
		}
		// const x, const [x, y], let x
		if t.text == "const" || t.text == "let" {
			if next == "[" {
				for j := i + 2; toks[j].text != "]"; j++ {
					if toks[j].ident {
						declare(toks[j].text)
					}
				}
			} else {
				declare(next)
			}
		}
		// f(x, y) { and (x, y) => and catch (e) {
		if t.text == ")" && (next == "{" || next == "=>") {
			depth, j := 0, i
			for ; ; j-- {
				if toks[j].text == ")" {
					depth++
				} else if toks[j].text == "(" {
					if depth--; depth == 0 {
						break
					}
				}
			}
			switch at(j - 1).text {
			case "if", "for", "while":
			default:
				for _, t := range toks[j:i] {
					if t.ident {
						declare(t.text)
					}
				}
			}
		}
	}
	local := map[string]string{}
	next := 0
	for _, name := range order {
		if property[name] || outer[name] != "" {
			taken[name] = true
		}
	}
	for _, name := range order {
		if !property[name] && outer[name] == "" {
			local[name], next = shortName(taken, next)
		}
	}

	var b strings.Builder
	last := ""
	for i, t := range toks {
		text := t.text
		if t.ident && at(i-1).text != "." && at(i-1).text != "?." {
			if text == "true" {
				text = "!0"
			} else if text == "false" {
				text = "!1"
			} else if name := outer[text]; name != "" {
				text = name
			} else if name := local[text]; name != "" {
				text = name
			}
		}
		if last != "" {
			prev := toks[i-1]
			switch {
			case t.newline && endsStatement(prev) && startsStatement(t):
				b.WriteByte('\n')
			case isWord(last[len(last)-1]) && isWord(text[0]):
				b.WriteByte(' ')
			}
		}
		b.WriteString(text)
		last = text
	}
	return b.String()
}

func isWord(c byte) bool { return js.IsIdent("a" + string(c)) }

func endsStatement(t jsToken) bool {
	switch t.text {
	case ")", "]", "}":
		return true
	case "else":
		return false
	}
	return t.ident || isWord(t.text[0]) || t.text[0] == '"'
}

func startsStatement(t jsToken) bool {
	return t.ident || t.text == "["
}
