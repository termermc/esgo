package main

func average(ns []int) int {
	sum := 0
	for _, n := range ns {
		sum += n
	}
	return sum / len(ns)
}

func main() {
	println(average([]int{1, 2, 5, 6}))
	a, b := -7, 2
	println(a/b, a%b)

	n := 100
	n /= 3
	println(n)
}
