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

// Pow is only used as a function value. The compiler turns calls into x ** y.
//
//js:inline
func Pow(x, y float64) float64 { return js.Global().Get("Math").Call("pow", x, y).Float() }

//js:inline
func Max(x, y float64) float64 { return js.Global().Get("Math").Call("max", x, y).Float() }

//js:inline
func Min(x, y float64) float64 { return js.Global().Get("Math").Call("min", x, y).Float() }

//js:inline
func IsNaN(f float64) bool { return js.Global().Get("Number").Call("isNaN", f).Bool() }

//js:inline
func Sin(x float64) float64 { return js.Global().Get("Math").Call("sin", x).Float() }

//js:inline
func Cos(x float64) float64 { return js.Global().Get("Math").Call("cos", x).Float() }

//js:inline
func Tan(x float64) float64 { return js.Global().Get("Math").Call("tan", x).Float() }

//js:inline
func Asin(x float64) float64 { return js.Global().Get("Math").Call("asin", x).Float() }

//js:inline
func Acos(x float64) float64 { return js.Global().Get("Math").Call("acos", x).Float() }

//js:inline
func Atan(x float64) float64 { return js.Global().Get("Math").Call("atan", x).Float() }

//js:inline
func Exp(x float64) float64 { return js.Global().Get("Math").Call("exp", x).Float() }

//js:inline
func Exp2(x float64) float64 { return Pow(2, x) }

//js:inline
func Expm1(x float64) float64 { return js.Global().Get("Math").Call("expm1", x).Float() }

//js:inline
func Log(x float64) float64 { return js.Global().Get("Math").Call("log", x).Float() }

//js:inline
func Log2(x float64) float64 { return js.Global().Get("Math").Call("log2", x).Float() }

//js:inline
func Log10(x float64) float64 { return js.Global().Get("Math").Call("log10", x).Float() }

//js:inline
func Cbrt(x float64) float64 { return js.Global().Get("Math").Call("cbrt", x).Float() }

//js:inline
func Atan2(y, x float64) float64 { return js.Global().Get("Math").Call("atan2", y, x).Float() }

//js:inline
func Hypot(p, q float64) float64 { return js.Global().Get("Math").Call("hypot", p, q).Float() }

//js:inline
func NaN() float64 { return js.Global().Get("NaN").Float() }

func Inf(sign int) float64 {
	if sign >= 0 {
		return js.Global().Get("Infinity").Float()
	}
	return -js.Global().Get("Infinity").Float()
}

func IsInf(f float64, sign int) bool {
	return sign >= 0 && f == Inf(1) || sign <= 0 && f == Inf(-1)
}

// Round rounds halves away from zero, unlike JavaScript.
func Round(x float64) float64 {
	t := Trunc(x)
	if Abs(x-t) >= 0.5 {
		return t + js.Global().Get("Math").Call("sign", x).Float()
	}
	return t
}
