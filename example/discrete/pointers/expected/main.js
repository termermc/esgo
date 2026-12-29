function inc(p) {
  p.v++
}

function main() {
  const x = { v: 1 }
  let y = 1
  inc(x)
  y++
  console.log(x.v, y)

  let total = 0
  const add = (n) => { total += n }
  add(2)
  add(3)
  console.log(total)

  const c = { N: 0 }
  inc({ get v() { return c.N }, set v($v) { c.N = $v } })
  console.log(c.N)
}

main()
