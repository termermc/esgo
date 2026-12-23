import * as errors from "./errors.js"
import { GoPanic, sleep, tryAwait } from "./polyfills.js"

function double(n) {
  return (async () => {
    await sleep(5)
    if (n > 10) {
      throw new GoPanic(errors.New("too big"))
    }
    return n * 2
  })()
}

async function total(ns) {
  let sum = 0
  for (const n of ns) {
    sum += await double(n)
  }
  return sum
}

async function report() {
  if (await total([1, 2, 3]) === 12) {
    return "twelve"
  }
  return "wrong"
}

function label(s) {
  return "result: " + s
}

async function main() {
  console.log(label(await report()))

  const [, err] = await tryAwait(double(11), () => 0)
  console.log(err.Error())
}

await main()
