import * as ui from "./pkg.termer.net/esgo/examples/ui.js"

function matching(states, query) {
  const out = []
  for (const s of states) {
    if (s.toLowerCase().includes(query.toLowerCase())) {
      out.push(s)
    }
  }
  return out
}

export function Search(h) {
  let query = h.props.InitialQuery
  let input

  return () => {
    return ui.Div(
      ui.Form(
        ui.On("submit", async (ctx, e) => {
          e.preventDefault()
          query = input.value.trim()
          await ui.Handle_Update(h)
          input.select()
        }),
        ui.Input(
          ui.Attr("value", query),
          ui.Ref((el) => { input = el }),
        ),
        ui.Button(ui.Text("Search")),
      ),
      ui.If(query === "", ui.P(ui.Text("Enter a state name."))),
      ui.If(query !== "", ui.Ul(
        ui.Map(matching(h.props.States, query), (s) => {
          return ui.Li(ui.Text(s))
        }),
      )),
    )
  }
}
