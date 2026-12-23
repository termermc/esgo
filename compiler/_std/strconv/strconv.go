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

var ErrSyntax error = &message{"invalid syntax"}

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
