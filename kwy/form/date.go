package form

import (
	"errors"
	"strconv"
)

// Date is a day in the calendar, without a time or time zone. Its zero value is no date.
//
//js:ref
type Date struct {
	Year       int
	Month, Day int // from 1
}

// String returns the date as in 2026-01-31.
func (d Date) String() string {
	return digits(d.Year, 4) + "-" + digits(d.Month, 2) + "-" + digits(d.Day, 2)
}

// Compare returns a negative number if d is before other, 0 if they are the same day, and
// a positive number if d is after it.
func (d Date) Compare(other Date) int {
	if d.Year != other.Year {
		return d.Year - other.Year
	}
	if d.Month != other.Month {
		return d.Month - other.Month
	}
	return d.Day - other.Day
}

func digits(n, count int) string {
	s := strconv.Itoa(n)
	for len(s) < count {
		s = "0" + s
	}
	return s
}

var errDate = errors.New("Enter a date.")

// ParseDate returns the date for a text such as 2026-01-31, which is also what browsers
// send.
func ParseDate(s string) (Date, error) {
	n := len(s)
	if n < 10 || n > 12 || s[n-3] != '-' || s[n-6] != '-' {
		return Date{}, errDate
	}
	number := func(s string) int {
		n := 0
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				return -1
			}
			n = n*10 + int(s[i]-'0')
		}
		return n
	}
	d := Date{number(s[:n-6]), number(s[n-5 : n-3]), number(s[n-2:])}
	if d.Year < 1 || d.Month < 1 || d.Month > 12 || d.Day < 1 || d.Day > daysIn(d.Year, d.Month) {
		return Date{}, errDate
	}
	return d, nil
}

func daysIn(year, month int) int {
	switch month {
	case 2:
		if year%4 == 0 && (year%100 != 0 || year%400 == 0) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

// Date adds a field for a day. Its rules can be MinDate and MaxDate.
func (f *Form) Date(name string, rules ...Rule) *Field[Date] {
	return f.add(name, "date", ParseDate, func(d Date) string {
		if d.Year == 0 {
			return ""
		}
		return d.String()
	}, rules)
}

// MinDate is the earliest date.
func MinDate(d Date) Rule {
	return func(c *control) { c.rule("min", d.String(), tooEarly(d)) }
}

// MaxDate is the latest date. A limit that depends on today differs between the server and
// an island, so an island should get it from its props.
func MaxDate(d Date) Rule {
	return func(c *control) { c.rule("max", d.String(), tooLate(d)) }
}
