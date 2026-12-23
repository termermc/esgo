package shape

type Point struct {
	X, Y float64
	name string
}

func (p *Point) Move() { p.X++ }

type Lines []Point
