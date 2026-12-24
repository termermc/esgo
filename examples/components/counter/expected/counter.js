import * as ui from "./pkg.termer.net/esgo/examples/ui.js"

export function Counter(h) {
  let count = h.props.InitialCount

  const step = (n) => {
    return ui.On("click", (ctx, e) => {
      count += n
      ui.Handle_Update(h)
    })
  }

  let isOpen = false

  return () => {
    return ui.Div(
      ui.Span(ui.Text(h.props.Label)),
      ui.Button(step(-1), ui.Text("−")),
      ui.Span(ui.Text(String(count))),
      ui.Button(step(1), ui.Text("+")),
      ui.Button(
        ui.Text("Open"),
        ui.On("click", (ctx, e) => {
          e.preventDefault()
          isOpen = true
          ui.Handle_Update(h)
        }),
      ),
      ui.If(isOpen,
        ui.Text("hello!!"),
      ),
    )
  }
}
