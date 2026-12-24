//go:build !js

package form

import (
	"crypto/rand"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"pkg.termer.net/esgo/weburl"
)

func newID() string { return rand.Text() }

// normal undoes how browsers send line breaks.
func normal(text string) string { return strings.ReplaceAll(text, "\r\n", "\n") }

// ifSet returns a check that only applies to fields that are not empty.
func ifSet(problem string, bad func(s string) bool) check {
	return func(s string) string {
		if s != "" && bad(s) {
			return problem
		}
		return ""
	}
}

func missing() check {
	return func(s string) string {
		if s == "" {
			return "Fill in this field."
		}
		return ""
	}
}

func length(s string) int {
	n := 0
	for _, r := range s {
		n += max(1, utf16.RuneLen(r))
	}
	return n
}

func tooShort(n int) check {
	return ifSet("Use at least "+strconv.Itoa(n)+" characters.", func(s string) bool { return length(s) < n })
}

func tooLong(n int) check {
	return ifSet("Use at most "+strconv.Itoa(n)+" characters.", func(s string) bool { return length(s) > n })
}

func tooLow(n float64) check {
	return ifSet("Enter "+formatNumber(n)+" or more.", func(s string) bool { v, err := parseNumber(s); return err == nil && v < n })
}

func tooHigh(n float64) check {
	return ifSet("Enter "+formatNumber(n)+" or less.", func(s string) bool { v, err := parseNumber(s); return err == nil && v > n })
}

func tooEarly(min Date) check {
	return ifSet("Enter "+min.String()+" or later.", func(s string) bool { d, err := ParseDate(s); return err == nil && d.Compare(min) < 0 })
}

func tooLate(max Date) check {
	return ifSet("Enter "+max.String()+" or earlier.", func(s string) bool { d, err := ParseDate(s); return err == nil && d.Compare(max) > 0 })
}

// DateOf returns the date of a time, in the time's own location. It only exists on a
// server.
func DateOf(t time.Time) Date {
	year, month, day := t.Date()
	return Date{year, int(month), day}
}

// From https://html.spec.whatwg.org/multipage/input.html#valid-e-mail-address
var email = regexp.MustCompile("^[a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$")

func notEmail() check {
	return ifSet("Enter an email address.", func(s string) bool { return !email.MatchString(s) })
}

func notURL() check {
	return ifSet("Enter a complete URL.", func(s string) bool { _, err := weburl.Parse(s); return err != nil })
}

func mismatch(expr, hint string) check {
	re := regexp.MustCompile("^(?:" + expr + ")$")
	return ifSet(hint, func(s string) bool { return !re.MatchString(s) })
}
