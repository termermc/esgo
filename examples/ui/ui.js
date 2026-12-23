// Hand-written browser stand-in for ui.go. This is not expected esgo output. It
// re-renders to an in-memory tree so that tests can inspect it and fire events.

const escape = (s) =>
  s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&#34;", "'": "&#39;" })[c])

export function El(tag, ...items) {
  const node = { tag, attrs: [], kids: [], on: {}, ref: null }
  for (const item of items) {
    if (item == null) continue
    if (item.kids || item.text !== undefined) node.kids.push(item)
    else if (item.attr) node.attrs.push(item.attr)
    else if (item.on) node.on[item.on] = item.f
    else if (item.ref) node.ref = item.ref
  }
  return node
}

export const Div = (...items) => El("div", ...items)
export const Span = (...items) => El("span", ...items)
export const P = (...items) => El("p", ...items)
export const Ul = (...items) => El("ul", ...items)
export const Li = (...items) => El("li", ...items)
export const Form = (...items) => El("form", ...items)
export const Input = (...items) => El("input", ...items)
export const Button = (...items) => El("button", ...items)
export const Text = (text) => ({ text })
export const Attr = (name, value) => ({ attr: [name, value] })
export const Key = () => null
export const On = (on, f) => ({ on, f })
export const Ref = (ref) => ({ ref })
export const If = (cond, node) => (cond ? node : null)
const Map$ = (s, f) => ({ kids: s.map((v) => f(v)) })
export { Map$ as Map }

export function Handle_Update(h) { return h.update() }
export function Handle_Mounted(h, f) { h.mounted.push(f) }
export function Handle_Cleanup(h, f) { h.cleanup.push(f) }
export function Handle_Submit(h, method, url) { return h.submit(method, url) }

function html(n) {
  if (n.text !== undefined) return escape(n.text)
  const kids = n.kids.map(html).join("")
  if (!n.tag) return kids
  const open = `<${n.tag}${n.attrs.map(([k, v]) => ` ${k}="${escape(v)}"`).join("")}>`
  return n.tag === "input" ? open : `${open}${kids}</${n.tag}>`
}

function walk(n, visit) {
  visit(n)
  for (const kid of n.kids ?? []) walk(kid, visit)
}

function create(props) {
  return { props, mounted: [], cleanup: [], update() {}, submit() {} }
}

export function RenderToString(component, props) {
  return html(component(create(props))())
}

// Renders a component and returns helpers for tests.
export function mount(component, props, elements = {}) {
  const h = create(props)
  const render = component(h)
  let tree
  const draw = () => {
    tree = render()
    walk(tree, (n) => n.ref?.(elements[n.tag]))
  }
  h.update = async () => draw()
  draw()
  for (const f of h.mounted) f()
  return {
    h,
    html: () => html(tree),
    fire(event, index = 0, e = { preventDefault() {} }) {
      const found = []
      walk(tree, (n) => n.on?.[event] && found.push(n.on[event]))
      return found[index]({ Err: () => null }, e)
    },
    remove() { for (const f of h.cleanup) f() },
  }
}
