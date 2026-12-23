package main

import "math"

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func isPrime(n int) bool {
	for i := 2; i*i <= n; i++ {
		if n%i == 0 {
			return false
		}
	}
	return n > 1
}

func main() {
	println(gcd(48, 36), -9/4, -9%4, 9/-4)
	n := 0
	for i := range 100 {
		if isPrime(i) {
			n++
		}
	}
	println(n)
	x := 17
	x /= 4
	x *= 3
	x -= 1
	x %= 7
	println(x)
	f := 10.75
	println(int(f), int(-f), int(math.Floor(-f)), int(math.Ceil(f)), int(math.Sqrt(81)))
	println(min(3, 1, 2), max(4, 9), int(math.Abs(-3)))
	a := []int{10, 20}
	a[1] /= 3
	a[0]--
	println(a[0], a[1])
	b := byte('a')
	println(b, rune(b)+1)
	avg := float64(7) / 2
	println(avg == 3.5, 7/2.0 == 3.5)
	println(-(-x), +x)
	println(-5/x, (1+2)*3, 1-(2-3), 10-(4+3), 2*(3+4)/2)
}
