package main

import (
	"errors"
	"slices"
	"strconv"
	"strings"
)

// A tiny expression parser and evaluator.
type Expr interface {
	Eval(env map[string]int) (int, error)
}

type Num int
type Var string
type Bin struct {
	Op   byte
	L, R Expr
}

func (n Num) Eval(map[string]int) (int, error) { return int(n), nil }

func (v Var) Eval(env map[string]int) (int, error) {
	if x, ok := env[string(v)]; ok {
		return x, nil
	}
	return 0, errors.New("undefined: " + string(v))
}

func (b *Bin) Eval(env map[string]int) (int, error) {
	l, err := b.L.Eval(env)
	if err != nil {
		return 0, err
	}
	r, err := b.R.Eval(env)
	if err != nil {
		return 0, err
	}
	switch b.Op {
	case '+':
		return l + r, nil
	case '-':
		return l - r, nil
	case '*':
		return l * r, nil
	case '/':
		if r == 0 {
			return 0, errors.New("divide by zero")
		}
		return l / r, nil
	}
	return 0, errors.New("bad op " + string(rune(b.Op)))
}

type Parser struct {
	src string
	pos int
}

func (p *Parser) peek() byte {
	for p.pos < len(p.src) && p.src[p.pos] == ' ' {
		p.pos++
	}
	if p.pos == len(p.src) {
		return 0
	}
	return p.src[p.pos]
}

func (p *Parser) expr(prec int) (Expr, error) {
	left, err := p.atom()
	if err != nil {
		return nil, err
	}
	for {
		op := p.peek()
		level := strings.Index("+-*/", string(rune(op)))
		if op == 0 || level < 0 || level/2 < prec {
			return left, nil
		}
		p.pos++
		right, err := p.expr(level/2 + 1)
		if err != nil {
			return nil, err
		}
		left = &Bin{op, left, right}
	}
}

func (p *Parser) atom() (Expr, error) {
	c := p.peek()
	start := p.pos
	switch {
	case c == '(':
		p.pos++
		e, err := p.expr(0)
		if err != nil {
			return nil, err
		}
		if p.peek() != ')' {
			return nil, errors.New("expected )")
		}
		p.pos++
		return e, nil
	case c >= '0' && c <= '9':
		for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
			p.pos++
		}
		n, err := strconv.Atoi(p.src[start:p.pos])
		return Num(n), err
	case c >= 'a' && c <= 'z':
		for p.pos < len(p.src) && p.src[p.pos] >= 'a' && p.src[p.pos] <= 'z' {
			p.pos++
		}
		return Var(p.src[start:p.pos]), nil
	}
	return nil, errors.New("unexpected " + strconv.Itoa(int(c)))
}

type Entry struct {
	Word  string
	Count int
}

func words(text string) []Entry {
	counts := map[string]int{}
	for _, w := range strings.Fields(strings.ToLower(text)) {
		counts[w]++
	}
	var out []Entry
	for w, n := range counts {
		out = append(out, Entry{w, n})
	}
	slices.SortFunc(out, func(a, b Entry) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Index("abcdefghijklmnopqrstuvwxyz", a.Word[:1]) - strings.Index("abcdefghijklmnopqrstuvwxyz", b.Word[:1])
	})
	return out
}

type Matrix [][]float64

func (m Matrix) Mul(o Matrix) Matrix {
	out := make(Matrix, len(m))
	for i := range m {
		out[i] = make([]float64, len(o[0]))
		for j := range o[0] {
			for k := range o {
				out[i][j] += m[i][k] * o[k][j]
			}
		}
	}
	return out
}

func main() {
	env := map[string]int{"x": 5, "y": 7}
	for _, src := range []string{"1 + 2 * 3", "(1+2)*3", "x*y - 10/3", "z + 1", "4 / (2-2)", "2 *", "(1", "10-3-2"} {
		p := &Parser{src: src}
		e, err := p.expr(0)
		if err != nil {
			println(src, "parse error:", err.Error())
			continue
		}
		v, err := e.Eval(env)
		if err != nil {
			println(src, "error:", err.Error())
			continue
		}
		println(src, "=", v)
	}
	for _, e := range words("the cat and the dog and the end") {
		println(e.Word, e.Count)
	}
	m := Matrix{{1, 2}, {3, 4}}
	r := m.Mul(m)
	println(int(r[0][0]), int(r[0][1]), int(r[1][0]), int(r[1][1]))
}
