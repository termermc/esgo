package form

import (
	"strconv"

	"pkg.termer.net/kwy"
)

// Rule restricts a field. A browser checks these rules itself, and shows its own
// messages, which are in the user's language. A server checks them again.
//
// Each rule has its own check and message, so a program only contains the ones that
// it uses. Code for browsers has none of the checks.
type Rule func(c *control)

func (c *control) rule(attr, value string, f check) {
	c.attrs = append(c.attrs, kwy.Attr(attr, value))
	if f != nil {
		c.checks = append(c.checks, f)
	}
}

// Required needs a field to have a value. A checkbox must be checked.
func Required(c *control) {
	c.required = true
	c.rule("required", "", missing())
}

// Secret keeps what was typed from being sent back to the browser.
func Secret(c *control) { c.secret = true }

// MinLength is the least number of characters, if there are any. Like browsers, it
// counts most emoji as two.
func MinLength(n int) Rule {
	return func(c *control) { c.rule("minlength", strconv.Itoa(n), tooShort(n)) }
}

// MaxLength is the highest number of characters, counted like MinLength does.
func MaxLength(n int) Rule {
	return func(c *control) { c.rule("maxlength", strconv.Itoa(n), tooLong(n)) }
}

// Min is the lowest number.
func Min(n float64) Rule {
	return func(c *control) { c.rule("min", formatNumber(n), tooLow(n)) }
}

// Max is the highest number.
func Max(n float64) Rule {
	return func(c *control) { c.rule("max", formatNumber(n), tooHigh(n)) }
}

// Email needs an email address, as HTML defines it.
func Email(c *control) {
	c.kind = "email"
	if f := notEmail(); f != nil {
		c.checks = append(c.checks, f)
	}
}

// URL needs a URL with a scheme, which can be any.
func URL(c *control) {
	c.kind = "url"
	if f := notURL(); f != nil {
		c.checks = append(c.checks, f)
	}
}

// Pattern needs the whole text to match a regular expression, which must mean the
// same in Go and JavaScript. Browsers show the hint with their message.
func Pattern(expr, hint string) Rule {
	f := mismatch(expr, hint)
	return func(c *control) {
		c.rule("pattern", expr, f)
		c.attrs = append(c.attrs, kwy.Attr("title", hint))
	}
}

// Message replaces the server's message for a rule. Browsers show their own.
func Message(rule Rule, text string) Rule {
	return func(c *control) {
		old := len(c.checks)
		rule(c)
		for i := old; i < len(c.checks); i++ {
			f := c.checks[i]
			c.checks[i] = func(s string) string {
				if f(s) == "" {
					return ""
				}
				return text
			}
		}
	}
}
