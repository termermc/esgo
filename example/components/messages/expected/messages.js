import * as dom from "./pkg.termer.net/esgo/dom.js"
import * as ui from "./pkg.termer.net/esgo/example/ui.js"
import { readInt, readObject, readString, unmarshal } from "./polyfills.js"

function Message_fromJSON(v, m) {
	v = readObject(v)
	m.Count = readInt(v.count, m.Count)
	m.Text = readString(v.message, m.Text)
	return m
}

export function Messages(h) {
	let messages = []
	let connected = false

	ui.Handle_Mounted(h, () => {
		const source = new EventSource(h.props.URL)
		ui.Handle_Cleanup(h, () => source.close())

		dom.EventSource_On(source, "open", (_) => {
			connected = true
			ui.Handle_Update(h)
		})
		dom.EventSource_On(source, "message", (e) => {
			const msg = { Count: 0, Text: "" }
			const err = unmarshal(e.data, Message_fromJSON, msg)
			if (err != null) {
				return
			}
			messages = [...messages, msg]
			ui.Handle_Update(h)
		})
		dom.EventSource_On(source, "error", (_) => {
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
