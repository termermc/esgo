function squares(n) {
  const out = []
  for (let i = 0; i < n; i++) {
    out.push(i * i)
  }
  return out
}

function main() {
  let s = squares(4)
  console.log(s.length, s[3])

  const t = s
  s = [...s, 99]
  console.log(t.length, s.length)

  const a = { Items: ["tea"] }
  const b = { ...a }
  b.Items = [...b.Items, "milk"]
  console.log(a.Items.length, b.Items.length)

  const log = []
  log.push("start", "stop")
  console.log(log.length)

  const mid = s.slice(1, 3)
  mid[0] = 42
  console.log(s[1], mid[0], s.slice(2).length)

  s = s.toSpliced(0, 2)
  console.log(s.length, s[0])
}

main()
