function Square_Area(s) { return s.Side * s.Side }
function Square_Grow(s) { s.Side++ }

class Square {
  constructor(Side) { this.Side = Side }
  Area() { return Square_Area(this) }
  Grow() { Square_Grow(this) }
}

function describe(p, s, format) {
  const area = format(s.Area())
  return area + " at " + format(p.X) + "," + format(p.Y)
}

function grow(p, s) {
  p = { ...p }
  s.Grow()
  return p.X
}

function twice(f) { return f() + f() }

function sum(p) {
  const y = p.Y
  const n = twice(() => y)
  return n + p.X
}

function changed(p, q) {
  p = { ...p }
  const n = twice(() => {
    q.X++
    return q.X
  })
  return n + p.X
}

function main() {
  const p = { X: 1, Y: 2 }
  const s = new Square(3)
  console.log(describe(p, s, (i) => String(i)))
  console.log(grow(p, s), Square_Area(s))
  console.log(sum(p), changed(p, p), p.X)
}

main()
