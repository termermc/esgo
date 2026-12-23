import * as ui from "./pkg.termer.net/esgo/examples/ui.js"
import { unmarshal } from "./polyfills.js"

function Message_fromJSON(m, v) {
  if (v.count != null) {
    m.Count = v.count
  }
  if (v.message != null) {
    m.Text = v.message
  }
  return m
}

export function Messages(h) {
  let messages = []
  let connected = false

  ui.Handle_Mounted(h, () => {
    const source = new EventSource(h.props.URL)
    ui.Handle_Cleanup(h, () => source.close())

    source.addEventListener("open", (e) => {
      connected = true
      ui.Handle_Update(h)
    })
    source.addEventListener("message", (e) => {
      const data = e.data
      const msg = { Count: 0, Text: "" }
      const err = unmarshal(data, msg, Message_fromJSON)
      if (err != null) {
        return
      }
      messages = [...messages, msg]
      ui.Handle_Update(h)
    })
    source.addEventListener("error", (e) => {
      connected = false
      source.close()
      ui.Handle_Update(h)
    })
  })

  return () => {
    let status = "Disconnected"
    if (connected) {
      status = "Connected"
    }
    return ui.Div(
      ui.P(ui.Text(status)),
      ui.If(messages.length === 0, ui.P(ui.Text("Waiting for messages..."))),
      ui.Ul(ui.Map(messages, (m) => {
        return ui.Li(ui.Key(m.Count), ui.Text("#" + String(m.Count) + " " + m.Text))
      })),
    )
  }
}
