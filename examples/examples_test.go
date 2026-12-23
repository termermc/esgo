package examples

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"pkg.termer.net/esgo/examples/components/cart"
	"pkg.termer.net/esgo/examples/components/counter"
	"pkg.termer.net/esgo/examples/components/messages"
	"pkg.termer.net/esgo/examples/components/search"
	"pkg.termer.net/esgo/examples/ui"
)

// TestDiscrete runs each example as native Go and runs its expected JavaScript,
// and checks that both print the same thing.
func TestDiscrete(t *testing.T) {
	bin := t.TempDir()
	if out, err := exec.Command("go", "build", "-o", bin, "./discrete/...").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	dirs, err := filepath.Glob("discrete/*")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range dirs {
		name := filepath.Base(dir)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := os.Stat(filepath.Join(bin, name)); err != nil {
				t.Skip("browser only")
			}
			native, err := exec.Command(filepath.Join(bin, name)).CombinedOutput()
			if err != nil {
				t.Fatalf("go: %v\n%s", err, native)
			}
			script, err := exec.Command("node", filepath.Join(dir, "expected/main.js")).CombinedOutput()
			if err != nil {
				t.Fatalf("node: %v\n%s", err, script)
			}
			if string(native) != string(script) {
				t.Errorf("output differs\n--- go\n%s--- js\n%s", native, script)
			}
		})
	}
}

// TestComponents renders each component in native Go, as a server would, then
// checks that its expected JavaScript starts from the same HTML and behaves
// correctly when used.
func TestComponents(t *testing.T) {
	cartProps := cart.Props{Items: []cart.Item{
		{ID: 1, Title: "Blue", Cents: 1250, Quantity: 2},
		{ID: 2, Title: "Kind", Cents: 905, Quantity: 1},
	}}
	counterProps := counter.Props{InitialCount: 5, Label: "<Likes> & \"more\""}
	messagesProps := messages.Props{URL: "/messages"}
	searchProps := search.Props{InitialQuery: "new", States: []string{
		"New York", "North Dakota", "South Dakota", "Newfoundland",
	}}

	native, err := json.Marshal(map[string]any{
		"Props": map[string]any{
			"Cart": cartProps, "Counter": counterProps, "Messages": messagesProps, "Search": searchProps,
		},
		"HTML": map[string]string{
			"Cart":     ui.RenderToString(cart.Cart, cartProps),
			"Counter":  ui.RenderToString(counter.Counter, counterProps),
			"Messages": ui.RenderToString(messages.Messages, messagesProps),
			"Search":   ui.RenderToString(search.Search, searchProps),
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("node", "--test", "components/components.test.js")
	cmd.Env = append(os.Environ(), "NATIVE="+string(native))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	t.Logf("%s", out)
}
