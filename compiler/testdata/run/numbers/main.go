package main

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

func main() {
	zero := 0.0
	for _, f := range []float64{0, -1 / math.Inf(1), 1, -1, 0.5, 1.5, 2.5, -2.5, 0.125, 0.375, 1.005, 100, 123456, 1234567, 1e6, 1e20, 1e21, 1.5e21, 1e23, 1.7976931348623157e308,
		1e-4, 1e-5, 1.25e-7, 5e-324, 0.1, 1.0 / 3, 299792458, 0.30000000000000004, 123456789.125, 1 / zero, -1 / zero, math.NaN()} {
		line := ""
		for _, prec := range []int{-1, 0, 1, 2, 10} {
			line += strconv.FormatFloat(f, 'f', prec, 64) + " "
		}
		println(line, strconv.FormatFloat(f, 'e', -1, 64), strconv.FormatFloat(f, 'g', -1, 64))
	}
	println(strconv.FormatFloat(float64(float32(0.1)), 'f', -1, 32), strconv.FormatFloat(16777216, 'g', -1, 32))
	for _, s := range []string{"", "0", "12", "-12", "+5", "255", "256", "ff", "1.5", "1e3", ".5", "5.", "abc", "-", "9999", "1x"} {
		u, err := strconv.ParseUint(s, 10, 8)
		i, err2 := strconv.ParseInt(s, 16, 16)
		f, err3 := strconv.ParseFloat(s, 64)
		println(s, u, i, strconv.FormatFloat(f, 'g', -1, 64))
		for _, err := range []error{err, err2, err3} {
			if err != nil {
				println(err.Error(), errors.Is(err, strconv.ErrRange))
			}
		}
	}
	println(strconv.FormatInt(-255, 16), strconv.FormatUint(255, 2), strconv.Quote("a\"b\n"))

	s := "  xx-hello, wörld-x "
	println(strings.Trim(s, " x"), strings.TrimLeft(s, " "), strings.TrimRight(s, " x-")+"|", strings.Trim("aaa", "a") == "")
	println(strings.IndexByte(s, 'h'), strings.LastIndexByte(s, 'h'), strings.IndexByte(s, 'q'), strings.IndexAny(s, "l-"), strings.IndexRune(s, 'e'))
	println(strings.ContainsAny(s, "qw"), strings.ContainsRune(s, 'ö'), strings.Map(func(r rune) rune {
		if r == 'l' {
			return -1
		}
		return r + 1
	}, "hello"))
	println(strings.IndexFunc("abc1", func(r rune) bool { return r < 'a' }), utf8.RuneCountInString("héé"))
	r, _ := utf8.DecodeRuneInString("é!")
	println(string(r))
	var b strings.Builder
	b.WriteByte('a')
	b.WriteRune('é')
	b.WriteString("z")
	println(b.String())
}
