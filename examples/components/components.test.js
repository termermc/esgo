// Drives the expected JavaScript for each component. Run through the Go test,
// which passes the HTML that native Go rendered for the same props.
import assert from "node:assert/strict"
import { mock, test } from "node:test"
import { mount, RenderToString } from "../ui/ui.js"
import { Cart } from "./cart/expected/cart.js"
import { Counter } from "./counter/expected/counter.js"
import { Messages } from "./messages/expected/messages.js"
import { Search } from "./search/expected/search.js"

const { Props: props, HTML: native } = JSON.parse(process.env.NATIVE)
const components = { Cart, Counter, Messages, Search }

for (const name in components) {
  test(`${name}: first render matches native Go`, () => {
    assert.equal(RenderToString(components[name], props[name]), native[name])
  })
}

test("Counter: counts", () => {
  const c = mount(Counter, props.Counter)
  c.fire("click", 1)
  c.fire("click", 1)
  c.fire("click", 0)
  assert.match(c.html(), /<span>6<\/span>/)
})

test("Search: searches, then selects the input after rendering", async () => {
  let selectedWith
  const input = { value: "  dakota ", select: () => { selectedWith = c.html() } }
  const c = mount(Search, props.Search, { input })
  await c.fire("submit")
  assert.match(selectedWith, /<li>North Dakota<\/li><li>South Dakota<\/li><\/ul>/)
})

test("Messages: connects, receives, ignores bad data, and closes", () => {
  let source
  globalThis.EventSource = class extends EventTarget {
    constructor(url) { super(); this.url = url; source = this }
    close() { this.closed = true }
  }
  const c = mount(Messages, props.Messages)
  assert.equal(source.url, "/messages")
  source.dispatchEvent(new Event("open"))
  source.dispatchEvent(new MessageEvent("message", { data: '{"count":1,"message":"hi"}' }))
  source.dispatchEvent(new MessageEvent("message", { data: "{" }))
  assert.equal(c.html(), "<div><p>Connected</p><ul><li>#1 hi</li></ul></div>")
  c.remove()
  assert.ok(source.closed)
})

test("Cart: undo, expiry, and failure", async () => {
  mock.timers.enable({ apis: ["setTimeout"] })
  const c = mount(Cart, props.Cart)
  const calls = []
  c.h.submit = async (method, url) => { calls.push(method + " " + url); return null }

  await c.fire("click", 0)
  assert.match(c.html(), /Blue removed<button>Undo<\/button>.*Total: \$9\.05/)
  await c.fire("click", 0)
  assert.match(c.html(), /Blue \$12\.50.*Total: \$34\.05/)
  mock.timers.tick(3000)
  assert.match(c.html(), /Blue \$12\.50/)

  await c.fire("click", 0)
  c.h.props = { Items: c.h.props.Items.slice(1) }
  mock.timers.tick(2000)
  assert.doesNotMatch(c.html(), /Blue/)

  c.h.submit = async () => ({ Error: () => "offline" })
  await c.fire("click", 0)
  assert.match(c.html(), /role="alert".*Kind \$9\.05/)
  assert.deepEqual(calls, ["DELETE /cart/1", "PUT /cart/1", "DELETE /cart/1"])
})
