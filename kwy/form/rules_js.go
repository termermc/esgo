//go:build js

package form

import "strconv"

// The browser checks these rules.

func missing() check                   { return nil }
func tooShort(n int) check             { return nil }
func tooLong(n int) check              { return nil }
func tooLow(n float64) check           { return nil }
func tooHigh(n float64) check          { return nil }
func tooEarly(d Date) check            { return nil }
func tooLate(d Date) check             { return nil }
func notEmail() check                  { return nil }
func notURL() check                    { return nil }
func mismatch(expr, hint string) check { return nil }
func normal(text string) string        { return text }

var lastID int

func newID() string {
	lastID++
	return strconv.Itoa(lastID)
}
