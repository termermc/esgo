package main

import "math"

func pair() (float64, float64) { return 2, 5 }

func apply(f func(x, y float64) float64, x, y float64) float64 { return f(x, y) }

func later(c chan float64) float64 { return <-c }

func main() {
	x, y, z := 2.0, 3.0, 2.0
	for range 2 {
		x++ // so that they are not constant
		println(math.Pow(x, y), math.Pow(2, x), math.Pow(x, 2)*y, y/math.Pow(x, 0), -math.Pow(x, y))
		println(math.Pow(-x, y), math.Pow(-2, y), math.Pow(-0.5, z), math.Pow(x, -z) < 1, math.Pow(4, -0.5))
		println(math.Pow(math.Pow(x, y), z), math.Pow(x, math.Pow(y, z)))
		println(math.Pow(x+1, y-1), math.Pow(x*2, z), 2*math.Pow(x, z)+1, math.Pow(math.Abs(-x), z))
		println(int(math.Pow(x, y))%5, math.Sqrt(math.Pow(x, 2)), math.Pow(float64(int(x)/2), z))
	}
	x = math.Pow(x, 2)
	x *= math.Pow(2, 2)
	println(x, math.Pow(pair()), apply(math.Pow, 2, 8), apply(func(x, y float64) float64 { return math.Pow(y, x) }, 2, 8))

	c := make(chan float64, 1)
	c <- 3
	println(math.Pow(later(c), 2))

	defer math.Pow(x, 2)
	math.Pow(x, 2)
	println(math.Pow(0, 0), math.IsNaN(math.Pow(-8, 1.0/3)), math.IsInf(math.Pow(0, -1), 1))

	println(math.Exp2(z), math.Exp2(-z), -math.Exp2(z+1), math.Exp2(math.Exp2(z)))
	println(math.Expm1(0), math.Expm1(1e-20), math.Abs(math.Expm1(1)-(math.E-1)) < 1e-12)
}
