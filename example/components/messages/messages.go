// Package messages is adapted from Remix's demos/sse message-stream.
package messages

import (
	"encoding/json/v2"
	"strconv"

	"pkg.termer.net/esgo/example/dom"
	"pkg.termer.net/esgo/example/ui"
)

type Props struct{ URL string }

type Message struct {
	Count int    `json:"count"`
	Text  string `json:"message"`
}

func Messages(h *ui.Handle[Props]) ui.Render {
	var messages []Message
	connected := false

	h.Mounted(func() {
		source := dom.NewEventSource(h.Props().URL)
		h.Cleanup(source.Close)

		source.On("open", func(data string) {
			connected = true
			h.Update()
		})
		source.On("message", func(data string) {
			var msg Message
			if err := json.Unmarshal([]byte(data), &msg); err != nil {
				return
			}
			messages = append(messages, msg)
			h.Update()
		})
		source.On("error", func(data string) {
			connected = false
			source.Close()
			h.Update()
		})
	})

	return func() ui.Node {
		status := "Disconnected"
		if connected {
			status = "Connected"
		}
		return ui.Div(
			ui.P(ui.Text(status)),
			ui.If(len(messages) == 0, ui.P(ui.Text("Waiting for messages..."))),
			ui.Ul(ui.Map(messages, func(m Message) ui.Node {
				return ui.Li(ui.Key(m.Count), ui.Text("#"+strconv.Itoa(m.Count)+" "+m.Text))
			})),
		)
	}
}
