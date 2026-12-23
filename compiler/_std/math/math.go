// Package math is esgo's version of the standard library package.
package math

import "syscall/js"

//js:inline
func Floor(x float64) float64 { return js.Global().Get("Math").Call("floor", x).Float() }

//js:inline
func Ceil(x float64) float64 { return js.Global().Get("Math").Call("ceil", x).Float() }

//js:inline
func Trunc(x float64) float64 { return js.Global().Get("Math").Call("trunc", x).Float() }

//js:inline
func Abs(x float64) float64 { return js.Global().Get("Math").Call("abs", x).Float() }

//js:inline
func Sqrt(x float64) float64 { return js.Global().Get("Math").Call("sqrt", x).Float() }

//js:inline
func Pow(x, y float64) float64 { return js.Global().Get("Math").Call("pow", x, y).Float() }

//js:inline
func Max(x, y float64) float64 { return js.Global().Get("Math").Call("max", x, y).Float() }

//js:inline
func Min(x, y float64) float64 { return js.Global().Get("Math").Call("min", x, y).Float() }

//js:inline
func IsNaN(f float64) bool { return js.Global().Get("Number").Call("isNaN", f).Bool() }
