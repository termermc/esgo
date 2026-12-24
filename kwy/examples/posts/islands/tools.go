package islands

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/dom"
)

type stored struct {
	Name string `json:"name"`
	Size int    `json:"size"`
}

type picked struct {
	Name  string
	Count int
}

type ToolsProps struct{}

// Tools uses the rest of package dom.
func Tools(h *Handle[ToolsProps]) Render {
	var dialog, input dom.Element
	var cancel context.CancelFunc
	log, progress := "", 0
	say := func(s string) {
		log = s
		h.Update()
	}
	send := func(ctx context.Context, r *dom.Request) {
		res, err := dom.Fetch(ctx, r)
		switch {
		case errors.Is(err, context.Canceled):
			say("canceled")
		case errors.Is(err, context.DeadlineExceeded):
			say("too late")
		case errors.Is(err, dom.ErrNetwork):
			say("no network")
		case err != nil:
			say("other error")
		case res.Status != 200:
			say("status " + strconv.Itoa(res.Status) + " " + res.Header("X-Reason") + res.Header("X-None"))
		default:
			var file stored
			if err := json.Unmarshal([]byte(res.Text), &file); err != nil {
				say("not JSON")
				return
			}
			say(file.Name + " " + strconv.Itoa(file.Size) + " " + strconv.FormatBool(progress == 100))
		}
	}
	button := func(id string, f Handler) Node {
		return Button(ID(id), Attr("type", "button"), On("click", f), Text(id))
	}
	return func() Node {
		return Div(ID("tools"),
			On("pick", func(ctx context.Context, e dom.Event) {
				d := dom.Detail[picked](e)
				if d.Count > 1 {
					e.PreventDefault()
				}
				log += d.Name + strconv.Itoa(d.Count)
			}),
			P(ID("log"), Text(log)),
			El("dialog", Ref(func(el dom.Element) { dialog = el }),
				On("close", func(ctx context.Context, e dom.Event) { say("closed: " + e.Target().ReturnValue()) }),
				El("form", Attr("method", "dialog"), Button(ID("yes"), Attr("value", "yes"), Text("Yes"))),
				button("no", func(_ context.Context, _ dom.Event) { dialog.Close("no") })),
			button("ask", func(_ context.Context, _ dom.Event) { dialog.ShowModal() }),
			button("dispatch", func(_ context.Context, _ dom.Event) {
				log = ""
				first := dom.Dispatch(dialog, "pick", picked{"a", 1})
				second := dom.Dispatch(dialog, "pick", picked{"b", 2})
				say(log + " " + strconv.FormatBool(first) + " " + strconv.FormatBool(second))
			}),
			button("later", func(_ context.Context, _ dom.Event) { time.AfterFunc(20*time.Millisecond, func() { say("later") }) }),
			Input(ID("files"), Attr("type", "file"), Ref(func(el dom.Element) { input = el })),
			button("send", func(ctx context.Context, _ dom.Event) {
				file := input.Files()[0]
				data := dom.NewFormData()
				data.Add("name", file.Name()+" "+file.Type())
				data.AddFile("file", file)
				send(ctx, &dom.Request{Method: "POST", URL: "/@upload", Body: data.Body(), Progress: func(sent, total int) {
					progress = sent * 100 / total
				}})
			}),
			button("raw", func(ctx context.Context, _ dom.Event) {
				send(ctx, &dom.Request{Method: "PUT", URL: "/@raw", Header: map[string]string{"X-Name": "raw"}, Body: input.Files()[0].Body()})
			}),
			button("text", func(ctx context.Context, _ dom.Event) {
				send(ctx, &dom.Request{Method: "PUT", URL: "/@raw", Header: map[string]string{"X-Name": "text"}, Body: dom.Text("é")})
			}),
			button("missing", func(ctx context.Context, _ dom.Event) { send(ctx, &dom.Request{URL: "/@missing"}) }),
			button("broken", func(ctx context.Context, _ dom.Event) { send(ctx, &dom.Request{URL: "/@broken"}) }),
			button("slow", func(ctx context.Context, _ dom.Event) {
				ctx, cancel = context.WithCancel(ctx)
				send(ctx, &dom.Request{URL: "/@slow"})
			}),
			button("stop", func(_ context.Context, _ dom.Event) { cancel() }),
			button("timeout", func(ctx context.Context, _ dom.Event) {
				ctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
				defer cancel()
				send(ctx, &dom.Request{URL: "/@slow"})
			}))
	}
}
