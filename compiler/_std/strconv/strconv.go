// Package strconv is esgo's version of the standard library package.
package strconv

import "syscall/js"

//js:inline
func Itoa(i int) string { return js.Global().Call("String", i).String() }

//js:inline
func FormatBool(b bool) string { return js.Global().Call("String", b).String() }

type NumError struct {
	Func string
	Num  string
	Err  error
}

type message struct{ s string }

func (m *message) Error() string { return m.s }

var (
	ErrSyntax error = &message{"invalid syntax"}
	ErrRange  error = &message{"value out of range"}
)

func (e *NumError) Error() string {
	return "strconv." + e.Func + ": parsing \"" + e.Num + "\": " + e.Err.Error()
}

func (e *NumError) Unwrap() error { return e.Err }

func Atoi(s string) (int, error) {
	digits := s
	if len(s) > 0 && (s[0] == '-' || s[0] == '+') {
		digits = s[1:]
	}
	valid := digits != ""
	for _, r := range digits {
		if r < '0' || r > '9' {
			valid = false
		}
	}
	if !valid {
		return 0, &NumError{"Atoi", s, ErrSyntax}
	}
	return js.Global().Call("Number", s).Int(), nil
}

func isNumber(s string, base int) bool {
	for i := range len(s) {
		c := s[i] | 0x20
		digit := 99
		if '0' <= s[i] && s[i] <= '9' {
			digit = int(s[i]) - '0'
		} else if 'a' <= c && c <= 'z' {
			digit = int(c) - 'a' + 10
		}
		if digit >= base {
			return false
		}
	}
	return s != ""
}

// limit returns 2 to the power of a number of bits. JavaScript numbers hold
// integers up to 2^53, so larger ones are out of range.
func limit(bits int) float64 {
	if bits == 0 || bits > 53 {
		bits = 53
	}
	return js.Global().Get("Math").Call("pow", 2, bits).Float()
}

func ParseUint(s string, base, bitSize int) (uint64, error) {
	if base == 0 {
		base = 10
	}
	if !isNumber(s, base) {
		return 0, &NumError{"ParseUint", s, ErrSyntax}
	}
	n := js.Global().Call("parseInt", s, base).Float()
	if n >= limit(bitSize) {
		return uint64(limit(bitSize)) - 1, &NumError{"ParseUint", s, ErrRange}
	}
	return uint64(n), nil
}

func ParseInt(s string, base, bitSize int) (int64, error) {
	if base == 0 {
		base = 10
	}
	digits, sign := s, 1.0
	if len(s) > 0 && (s[0] == '-' || s[0] == '+') {
		digits = s[1:]
		if s[0] == '-' {
			sign = -1
		}
	}
	if !isNumber(digits, base) {
		return 0, &NumError{"ParseInt", s, ErrSyntax}
	}
	n := js.Global().Call("parseInt", digits, base).Float()
	most := limit(53)
	if bitSize > 0 && bitSize < 54 {
		most = limit(bitSize - 1)
	}
	if sign > 0 && n >= most {
		return int64(most) - 1, &NumError{"ParseInt", s, ErrRange}
	}
	if sign < 0 && n > most {
		return -int64(most), &NumError{"ParseInt", s, ErrRange}
	}
	return int64(sign * n), nil
}

// ParseFloat accepts decimal numbers.
func ParseFloat(s string, bitSize int) (float64, error) {
	valid := js.Global().Get("RegExp").New(`^[+-]?(\d+\.?\d*|\.\d+)(e[+-]?\d+)?$`, "i").Call("test", s).Bool()
	if !valid {
		return 0, &NumError{"ParseFloat", s, ErrSyntax}
	}
	return js.Global().Call("Number", s).Float(), nil
}

//js:inline
func FormatInt(i int64, base int) string { return js.ValueOf(i).Call("toString", base).String() }

//js:inline
func FormatUint(i uint64, base int) string { return js.ValueOf(i).Call("toString", base).String() }

// Quote returns s as a JSON string, which differs from Go for some characters that
// cannot be printed.
//
//js:inline
func Quote(s string) string { return js.Global().Get("JSON").Call("stringify", s).String() }

// FormatFloat supports the formats f, e, and g. Only f supports a precision other
// than -1.
func FormatFloat(f float64, fmt byte, prec, bitSize int) string {
	x := js.ValueOf(f)
	switch {
	case f != f:
		return "NaN"
	case f > 1.7976931348623157e308:
		return "+Inf"
	case f < -1.7976931348623157e308:
		return "-Inf"
	case fmt == 'f' && prec >= 0:
		return fixed(f, prec)
	case prec != -1 || fmt != 'f' && fmt != 'e' && fmt != 'g':
		panic("strconv.FormatFloat: format " + string(rune(fmt)) + " with this precision is not supported by esgo")
	}
	s := x.Call("toExponential").String()
	if bitSize == 32 {
		// The fewest digits that give the same float32.
		for n := range 9 {
			s = x.Call("toExponential", n).String()
			if js.Global().Get("Math").Call("fround", s).Float() == f {
				break
			}
		}
	}
	sign := ""
	if f < 0 || js.Global().Get("Object").Call("is", f, js.ValueOf(0).Float()*-1).Bool() {
		sign = "-"
	}
	at := js.ValueOf(s).Call("indexOf", "e").Int()
	exp, _ := Atoi(s[at+1:])
	digits := js.ValueOf(s[:at]).Call("replace", js.Global().Get("RegExp").New("[-.]", "g"), "").String()
	n := len(digits)
	if fmt == 'e' || fmt == 'g' && (exp < -4 || exp >= 6) {
		s = sign + digits[:1]
		if n > 1 {
			s += "." + digits[1:]
		}
		if exp < 0 {
			s += "e-"
			exp = -exp
		} else {
			s += "e+"
		}
		return s + js.Global().Call("String", exp).Call("padStart", 2, "0").String()
	}
	zeros := func(n int) string { return js.ValueOf("0").Call("repeat", n).String() }
	switch {
	case exp < 0:
		return sign + "0." + zeros(-exp-1) + digits
	case n <= exp+1:
		return sign + digits + zeros(exp+1-n)
	}
	return sign + digits[:exp+1] + "." + digits[exp+1:]
}

// fixed returns f with prec decimals. JavaScript rounds halves up, and Go to the
// nearest even digit.
func fixed(f float64, prec int) string {
	x := js.ValueOf(f)
	if f >= 1e21 || f <= -1e21 {
		s := js.Global().Call("BigInt", f).Call("toString").String()
		if prec > 0 {
			s += "." + js.ValueOf("0").Call("repeat", prec).String()
		}
		return s
	}
	s := x.Call("toFixed", prec).String()
	if f == 0 && js.Global().Get("Object").Call("is", f, js.ValueOf(0).Float()*-1).Bool() {
		return "-" + s
	}
	if prec > 70 {
		return s
	}
	full := x.Call("toFixed", prec+30).String()
	rest := full[len(full)-30:]
	if rest != "5"+js.ValueOf("0").Call("repeat", 29).String() {
		return s
	}
	down := full[:len(full)-30]
	if prec == 0 {
		down = down[:len(down)-1] // the decimal point
	}
	if (down[len(down)-1]-'0')%2 == 0 {
		return down
	}
	return s
}
