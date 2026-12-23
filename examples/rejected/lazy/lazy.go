package lazy

const Limit = 5

var Count = 1

type Plain struct{ X int }

func (p Plain) Double() int { return p.X * 2 }

type Nested struct{ Plain Plain }

func Small() {}
