function average(ns) {
  let sum = 0
  for (const n of ns) {
    sum += n
  }
  return Math.trunc(sum / ns.length)
}

function main() {
  console.log(average([1, 2, 5, 6]))
  const a = -7, b = 2
  console.log(Math.trunc(a / b), a % b)

  let n = 100
  n = Math.trunc(n / 3)
  console.log(n)
}

main()
