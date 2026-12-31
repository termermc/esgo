// Command browser checks what only browsers do. Another origin has the same server, and the
// same cookies, since those do not depend on the port.
package main

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"syscall/js"
	"time"

	"pkg.termer.net/esgo/dom"
	"pkg.termer.net/esgo/fetch"
)

var lines []string

func check(name string, got, want string) {
	if got == want {
		lines = append(lines, "ok "+name)
	} else {
		lines = append(lines, "FAIL "+name+": got "+got+", want "+want)
	}
}

// echo returns the lines about cookies and the referrer that the server got.
func echo(url string, o fetch.Options) string {
	res, err := fetch.Do(context.Background(), &fetch.Request{URL: url, Options: o})
	if err != nil {
		return "error"
	}
	text, err := res.Text()
	if err != nil {
		return "error"
	}
	return string(res.Type()) + " " + text
}

func main() {
	ctx := context.Background()
	other := js.Global().Get("other").String()
	origin := js.Global().Get("location").Get("origin").String()
	page := origin + "/?page"

	check("same origin", echo("/who", fetch.Options{}), "basic a=1 "+page)
	check("omit", echo("/who", fetch.Options{Credentials: fetch.CredentialsOmit}), "basic  "+page)
	check("other origin", echo(other+"/who", fetch.Options{}), "cors  "+origin+"/")
	check("include", echo(other+"/who", fetch.Options{Credentials: fetch.CredentialsInclude}), "cors a=1 "+origin+"/")
	check("mode", echo(other+"/who", fetch.Options{Mode: fetch.ModeSameOrigin}), "error")
	check("not allowed", echo(other+"/private", fetch.Options{}), "error")
	check("opaque", echo(other+"/private", fetch.Options{Mode: fetch.ModeNoCORS}), "opaque ")
	check("referrer policy", echo("/who", fetch.Options{ReferrerPolicy: fetch.ReferrerNone}), "basic a=1 ")
	check("referrer", echo("/who", fetch.Options{Referrer: "/else"}), "basic a=1 "+origin+"/else")

	first := echo("/cached", fetch.Options{})
	check("cached", echo("/cached", fetch.Options{}), first)
	check("only cached", echo("/cached", fetch.Options{Cache: fetch.CacheOnly, Mode: fetch.ModeSameOrigin}), first)
	check("not cached", echo("/user", fetch.Options{Cache: fetch.CacheOnly, Mode: fetch.ModeSameOrigin}), "error")
	if got := echo("/cached", fetch.Options{Cache: fetch.CacheNoStore}); got == first {
		check("no store", got, "another number")
	}

	res, err := fetch.Do(ctx, &fetch.Request{URL: "/redirect", Options: fetch.Options{Redirect: fetch.RedirectManual, Priority: fetch.PriorityLow, KeepAlive: true}})
	if err != nil {
		check("redirect", err.Error(), "")
	} else {
		check("redirect", string(res.Type())+res.StatusText(), "opaqueredirect")
	}

	file := js.Global().Get("File").New([]any{"text"}, "a.txt")
	res, err = fetch.Post(ctx, "/echo", fetch.Value(file))
	if err == nil {
		text, _ := res.Text()
		check("a file", text[strings.Index(text, "body"):], "body=text")
	} else {
		check("a file", err.Error(), "")
	}
	uploads(ctx, other, dom.File(file))
	fetch.Post(ctx, "/report", fetch.Text(strings.Join(lines, "\n")))
}

func uploads(ctx context.Context, other string, file dom.File) {
	// upload returns the status, the text, and the progress at the end.
	upload := func(r *fetch.Request) (*fetch.Response, string) {
		last := ""
		res, err := fetch.Upload(ctx, r, func(sent, total int) { last = strconv.Itoa(sent) + "/" + strconv.Itoa(total) })
		if err != nil {
			if e, ok := errors.AsType[*fetch.Error](err); ok && e.URL == r.URL {
				return nil, "error"
			}
			return nil, "another error"
		}
		text, err := res.Text()
		if err != nil {
			return res, "no text"
		}
		return res, strconv.Itoa(res.Status()) + " " + text + " " + last
	}
	big := strings.Repeat("x", 1<<20)
	res, got := upload(&fetch.Request{Method: "POST", URL: "/size", Body: fetch.Text(big)})
	check("upload", got, "200 1048576 1048576/1048576")
	check("upload response", string(res.Type())+" "+res.URL()+" "+res.Header().Get("X-One")+res.Header().Get("X-None"), "default "+js.Global().Get("origin").String()+"/size 1")
	body, _ := fetch.JSON(map[string]int{"a": 1})
	_, got = upload(&fetch.Request{Method: "POST", URL: "/echo", Body: body, Options: fetch.Options{Header: map[string]string{"X-One": "1"}}})
	check("upload JSON", got, `200 POST type=application/json one=1 length=true body={"a":1} 7/7`)
	_, got = upload(&fetch.Request{Method: "POST", URL: "/echo", Body: body, Options: fetch.Options{Header: map[string]string{"content-type": "a/b"}}})
	check("upload with a type", got, `200 POST type=a/b one= length=true body={"a":1} 7/7`)
	_, got = upload(&fetch.Request{Method: "PUT", URL: "/echo", Body: fetch.File(file)})
	check("upload a file", got, "200 PUT type= one= length=true body=text 4/4")
	form := fetch.NewFormData()
	form.Append("name", "value")
	form.AppendChosen("file", file)
	_, got = upload(&fetch.Request{Method: "POST", URL: "/echo", Body: fetch.Multipart(form)})
	if !strings.Contains(got, `filename=\"a.txt\"`) || !strings.Contains(got, "value") {
		check("upload a form", got, "a form")
	}
	_, got = upload(&fetch.Request{URL: "/empty"})
	check("upload without content", got, "204  ")
	res, _ = upload(&fetch.Request{URL: "/redirect"})
	check("upload redirected", res.URL(), js.Global().Get("origin").String()+"/user")
	res, _ = upload(&fetch.Request{Method: "POST", URL: "/none", Body: fetch.Text("a")})
	check("upload not found", strconv.Itoa(res.Status()), "404")

	_, got = upload(&fetch.Request{URL: "/user", Body: fetch.Text("a")})
	check("upload with GET", got, "error")
	_, got = upload(&fetch.Request{Method: "A B", URL: "/user"})
	check("upload with a bad method", got, "error")
	_, got = upload(&fetch.Request{Method: "POST", URL: "http://localhost:1/", Body: fetch.Text("a")})
	check("upload without a server", got, "error")
	check("upload cookies", second(upload(&fetch.Request{URL: other + "/who", Options: fetch.Options{Credentials: fetch.CredentialsInclude}})), "200 a=1 "+js.Global().Get("origin").String()+"/ ")

	c, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	_, err := fetch.Upload(c, &fetch.Request{Method: "POST", URL: "/never", Body: fetch.Text("a")}, func(int, int) {})
	if err != context.DeadlineExceeded {
		check("upload timeout", "another error", "")
	}
}

func second(_ *fetch.Response, s string) string { return s }
