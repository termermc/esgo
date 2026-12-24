// Package time is esgo's version of the standard library package.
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

//js:inline
func AfterFunc(d Duration, f func()) *Timer {
	return meta.As[*Timer](js.Global().Call("setTimeout", f, float64(d)/1e6))
}

//js:inline
func (t *Timer) Stop() bool { return js.Global().Call("clearTimeout", t).Bool() }

// Time is a point in time, in milliseconds.
type Time struct{ ms float64 }

func After(d Duration) <-chan Time {
	c := make(chan Time, 1)
	AfterFunc(d, func() {
		select {
		case c <- Time{js.Global().Get("Date").Call("now").Float()}:
		default:
		}
	})
	return c
}
