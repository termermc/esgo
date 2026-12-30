package weburl_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"pkg.termer.net/esgo/weburl"
)

// invalid allows half characters, which some cases have.
var invalid = jsontext.AllowInvalidUTF8(true)

func read(t *testing.T, name string, v any) {
	data, err := os.ReadFile("testdata/wpt/" + name)
	if err == nil {
		err = json.Unmarshal(data, v, invalid)
	}
	if err != nil {
		t.Fatal(err)
	}
}

var getters = map[string]func(weburl.URL) string{
	"href": weburl.URL.Href, "origin": weburl.URL.Origin, "protocol": weburl.URL.Protocol,
	"username": weburl.URL.Username, "password": weburl.URL.Password, "host": weburl.URL.Host,
	"hostname": weburl.URL.Hostname, "port": weburl.URL.Port, "pathname": weburl.URL.Pathname,
	"search": weburl.URL.Search, "hash": weburl.URL.Hash,
	"searchParams": func(u weburl.URL) string { return u.SearchParams().String() },
}

var setters = map[string]func(weburl.URL, string){
	"protocol": weburl.URL.SetProtocol, "username": weburl.URL.SetUsername, "password": weburl.URL.SetPassword,
	"host": weburl.URL.SetHost, "hostname": weburl.URL.SetHostname, "port": weburl.URL.SetPort,
	"pathname": weburl.URL.SetPathname, "search": weburl.URL.SetSearch, "hash": weburl.URL.SetHash,
}

func TestParse(t *testing.T) {
	var cases []jsontext.Value
	read(t, "urltestdata.json", &cases)
	n := 0
	for _, raw := range cases {
		var c map[string]any
		if json.Unmarshal(raw, &c, invalid) != nil {
			continue // a comment
		}
		n++
		input := c["input"].(string)
		u, err := weburl.Parse(input)
		if base, ok := c["base"].(string); ok {
			u, err = weburl.ParseRef(base, input)
		}
		if c["failure"] == true {
			if err == nil {
				t.Errorf("%q on %v: got %s, want an error", input, c["base"], u)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q on %v: %v", input, c["base"], err)
			continue
		}
		for name, get := range getters {
			if want, ok := c[name]; ok && get(u) != want {
				t.Errorf("%q on %v: %s is %q, want %q", input, c["base"], name, get(u), want)
			}
		}
	}
	if n < 900 {
		t.Errorf("only %d cases", n)
	}
}

func TestSetters(t *testing.T) {
	var cases map[string]jsontext.Value
	read(t, "setters_tests.json", &cases)
	for name, set := range setters {
		var list []struct {
			Href     string            `json:"href"`
			Value    string            `json:"new_value"`
			Expected map[string]string `json:"expected"`
		}
		if err := json.Unmarshal(cases[name], &list, invalid); err != nil || len(list) == 0 {
			t.Fatal(name, len(list), err)
		}
		for _, c := range list {
			u, err := weburl.Parse(c.Href)
			if err != nil {
				t.Fatal(err)
			}
			set(u, c.Value)
			for part, want := range c.Expected {
				if got := getters[part](u); got != want {
					t.Errorf("%s with %s %q: %s is %q, want %q", c.Href, name, c.Value, part, got, want)
				}
			}
		}
	}
}

// TestSame checks that a program does the same natively and in JavaScript.
func TestSame(t *testing.T) {
	want, err := exec.Command("go", "run", "./testdata/same").CombinedOutput()
	if err != nil {
		t.Fatalf("native: %v\n%s", err, want)
	}
	out := t.TempDir()
	if text, err := exec.Command("go", "run", "pkg.termer.net/esgo/compiler/cmd/esgo", "-o", out, "./testdata/same").CombinedOutput(); err != nil {
		t.Fatalf("esgo: %v\n%s", err, text)
	}
	entry := ""
	filepath.WalkDir(out, func(path string, _ os.DirEntry, _ error) error {
		if filepath.Base(path) == "same.js" || filepath.Base(path) == "main.js" {
			entry = path
		}
		return nil
	})
	got, err := exec.Command("node", entry).CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, got)
	}
	if string(got) != string(want) {
		t.Errorf("output differs\n--- go\n%s--- js\n%s", want, got)
	}
}
