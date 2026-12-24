// Package time is esgo's version of the standard library package. It has no time
// zones.
package time

import (
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

type Duration int64

// Timer is what setTimeout returns.
type Timer struct{}

//js:polyfill
//js:async
func sleep(ms float64)

//js:inline
func Sleep(d Duration) { sleep(float64(d) / 1e6) }

// task lets the functions given to AfterFunc wait, which the compiler cannot infer.
//
//js:async
type task func()

//js:inline
func AfterFunc(d Duration, f task) *Timer {
	return meta.As[*Timer](js.Global().Call("setTimeout", f, float64(d)/1e6))
}

//js:inline
func (t *Timer) Stop() bool { return js.Global().Call("clearTimeout", t).Bool() }

// Time is a point in time, in milliseconds since 1970. It can have a fraction, but
// is only exact to about a microsecond. The compiler knows that the zero value is
// the year 1.
type Time float64

const zero Time = -621355968e5

//js:inline
func Now() Time { return Time(js.Global().Get("Date").Call("now").Float()) }

//js:inline
func Unix(sec, nsec int64) Time { return Time(float64(sec)*1e3 + float64(nsec)/1e6) }

//js:inline
func UnixMilli(msec int64) Time { return Time(msec) }

//js:inline
func UnixMicro(usec int64) Time { return Time(float64(usec) / 1e3) }

//js:inline
func Since(t Time) Duration { return Duration((Now() - t) * 1e6) }

//js:inline
func Until(t Time) Duration { return Duration((t - Now()) * 1e6) }

//js:inline
func (t Time) Add(d Duration) Time { return t + Time(d)/1e6 }

//js:inline
func (t Time) Sub(u Time) Duration { return Duration((t - u) * 1e6) }

//js:inline
func (t Time) Before(u Time) bool { return t < u }

//js:inline
func (t Time) After(u Time) bool { return t > u }

//js:inline
func (t Time) Equal(u Time) bool { return t == u }

func (t Time) Compare(u Time) int {
	if t < u {
		return -1
	}
	if t > u {
		return 1
	}
	return 0
}

//js:inline
func (t Time) IsZero() bool { return t == zero }

//js:inline
func (t Time) Unix() int64 { return int64(js.Global().Get("Math").Call("floor", float64(t)/1e3).Int()) }

//js:inline
func (t Time) UnixMilli() int64 {
	return int64(js.Global().Get("Math").Call("floor", float64(t)).Int())
}

//js:inline
func (t Time) UnixMicro() int64 {
	return int64(js.Global().Get("Math").Call("round", float64(t)*1e3).Int())
}

// UnixNano is not exact, since the result does not fit in a JavaScript number.
//
//js:inline
func (t Time) UnixNano() int64 {
	return int64(js.Global().Get("Math").Call("round", float64(t)*1e6).Int())
}

//js:inline
func (d Duration) Nanoseconds() int64 { return int64(d) }

//js:inline
func (d Duration) Microseconds() int64 { return int64(d) / 1e3 }

//js:inline
func (d Duration) Milliseconds() int64 { return int64(d) / 1e6 }

//js:inline
func (d Duration) Seconds() float64 { return float64(d) / 1e9 }

//js:inline
func (d Duration) Minutes() float64 { return float64(d) / 6e10 }

//js:inline
func (d Duration) Hours() float64 { return float64(d) / 3.6e12 }

//js:inline
func (d Duration) Abs() Duration {
	return Duration(js.Global().Get("Math").Call("abs", float64(d)).Int())
}

func (d Duration) Truncate(m Duration) Duration {
	if m <= 0 {
		return d
	}
	return d - d%m
}

// Round rounds halves away from zero.
func (d Duration) Round(m Duration) Duration {
	if m <= 0 {
		return d
	}
	r := d % m
	switch {
	case r+r >= m:
		return d - r + m
	case r+r <= -m:
		return d - r - m
	}
	return d - r
}

func (d Duration) String() string {
	if d < 0 {
		return "-" + (-d).String()
	}
	text := func(x float64) string { return js.Global().Call("String", x).String() }
	n := float64(d)
	switch {
	case d == 0:
		return "0s"
	case n < 1e3:
		return text(n) + "ns"
	case n < 1e6:
		return text(n/1e3) + "µs"
	case n < 1e9:
		return text(n/1e6) + "ms"
	}
	s := text(float64(d%6e10)/1e9) + "s"
	if minutes := int64(d / 6e10); minutes > 0 {
		s = text(float64(minutes%60)) + "m" + s
		if minutes >= 60 {
			s = text(float64(minutes/60)) + "h" + s
		}
	}
	return s
}

func After(d Duration) <-chan Time {
	c := make(chan Time, 1)
	AfterFunc(d, func() {
		select {
		case c <- Now():
		default:
		}
	})
	return c
}
