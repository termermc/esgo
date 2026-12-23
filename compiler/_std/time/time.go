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
