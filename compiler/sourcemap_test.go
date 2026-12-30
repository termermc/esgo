package compiler

import (
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

type segment struct {
	line, col               int
	source, srcLine, srcCol int // source is -1 if there is none
	name                    string
}

type sourceMap struct {
	Sources        []string
	SourcesContent []string
	Names          []string
	Mappings       string
}

func parseMap(t *testing.T, text string) (sourceMap, []segment) {
	t.Helper()
	var m sourceMap
	if err := json.Unmarshal([]byte(text), &m); err != nil {
		t.Fatal(err)
	}
	var out []segment
	var source, srcLine, srcCol, name int
	for i, line := range strings.Split(m.Mappings, ";") {
		col := 0
		for _, seg := range strings.Split(line, ",") {
			if seg == "" {
				continue
			}
			var nums []int
			n, shift := 0, 0
			for _, c := range seg {
				d := strings.IndexRune(base64, c)
				n |= d & 31 << shift
				shift += 5
				if d&32 == 0 {
					if n&1 != 0 {
						n = -(n >> 1)
					} else {
						n >>= 1
					}
					nums = append(nums, n)
					n, shift = 0, 0
				}
			}
			if len(nums) != 1 && len(nums) != 4 && len(nums) != 5 {
				t.Fatalf("segment %q has %d fields", seg, len(nums))
			}
			col += nums[0]
			s := segment{line: i, col: col, source: -1}
			if len(nums) > 1 {
				source, srcLine, srcCol = source+nums[1], srcLine+nums[2], srcCol+nums[3]
				s.source, s.srcLine, s.srcCol = source, srcLine, srcCol
			}
			if len(nums) > 4 {
				name += nums[4]
				s.name = m.Names[name]
			}
			out = append(out, s)
		}
	}
	return m, out
}

// after returns the text at a position, whose column is in UTF-16 units.
func after(t *testing.T, text string, line, col int) string {
	t.Helper()
	lines := strings.Split(text, "\n")
	if line >= len(lines) {
		t.Fatalf("line %d is after the end", line+1)
	}
	units := utf16.Encode([]rune(lines[line]))
	if col > len(units) {
		t.Fatalf("column %d is after the end of line %d", col+1, line+1)
	}
	return string(utf16.Decode(units[col:]))
}

// inModule checks that a declaration's source map says the same as the part of the
// module's map that it comes from.
func inModule(t *testing.T, f File, d *Decl) {
	t.Helper()
	at := strings.Index(f.Code, d.Code)
	if at < 0 || strings.Count(f.Code, d.Code) > 1 {
		return // the same code twice
	}
	line := strings.Count(f.Code[:at], "\n")
	col := at - 1 - strings.LastIndex(f.Code[:at], "\n")
	_, all := parseMap(t, f.SourceMap)
	_, got := parseMap(t, d.SourceMap())
	var want []segment
	for _, s := range all {
		if s.line < line || s.line > line+strings.Count(d.Code, "\n") {
			continue
		}
		if s.line -= line; s.line == 0 {
			s.col = max(0, s.col-col)
		}
		if n := len(want); n > 0 && want[n-1].line == s.line && want[n-1].col == s.col {
			want = want[:n-1]
		}
		want = append(want, s)
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s %s: got mappings\n%+v\nwant\n%+v", f.Path, d.JS, got, want)
	}
}

// checkMap checks that the positions in a source map exist and are in order, and
// that each mapped name is at the position it comes from.
func checkMap(t *testing.T, name, code, text string) {
	t.Helper()
	m, segs := parseMap(t, text)
	for i, s := range segs {
		if i > 0 && (s.line < segs[i-1].line || s.line == segs[i-1].line && s.col <= segs[i-1].col) {
			t.Fatalf("%s: segments out of order: %+v, %+v", name, segs[i-1], s)
		}
		after(t, code, s.line, s.col)
		if s.source < 0 {
			continue
		}
		src := after(t, m.SourcesContent[s.source], s.srcLine, s.srcCol)
		if s.name != "" {
			_, last, _ := strings.Cut(s.name, ".")
			if !strings.HasPrefix(src, s.name) && !strings.HasPrefix(src, last) {
				t.Errorf("%s:%d:%d: name %s is mapped to %q", name, s.line+1, s.col+1, s.name, src)
			}
		}
	}
}

// TestSourceMaps checks the mappings of all test programs: positions must exist
// and be in order, and each mapped name must be at the position it comes from.
func TestSourceMaps(t *testing.T) {
	dirs, err := filepath.Glob("testdata/run/*")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range append(dirs, "testdata/trace") {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			t.Parallel()
			for _, dev := range []bool{false, true} {
				plain, err := Compile(Config{Development: dev, JSONv1: true}, "./"+dir)
				if err != nil {
					t.Fatal(err)
				}
				res, err := Compile(Config{Development: dev, SourceMaps: true, JSONv1: true}, "./"+dir)
				if err != nil {
					t.Fatal(err)
				}
				for i, f := range res.Files {
					comment := ""
					if f.SourceMap != "" {
						comment = "//# sourceMappingURL=" + filepath.Base(f.Path) + ".map\n"
					}
					if f.Code != plain.Files[i].Code+comment {
						t.Errorf("%s: source maps change the code", f.Path)
					}
					if f.Package == "" {
						continue
					}
					checkMap(t, f.Path, f.Code, f.SourceMap)
					for _, d := range f.Decls {
						if d.Code != "" {
							checkMap(t, f.Path+" "+d.JS, d.Code, d.SourceMap())
							inModule(t, f, &d)
						}
					}
				}
			}
		})
	}
}

// TestStackTraces checks that the stack trace of a panic has the same lines as
// in native Go.
func TestStackTraces(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "trace")
	if out, err := exec.Command("go", "build", "-gcflags=all=-l", "-o", bin, "./testdata/trace").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	native, _ := exec.Command(bin).CombinedOutput()
	lines := func(out []byte, re string) []string {
		var list []string
		for _, m := range regexp.MustCompile(re).FindAllSubmatch(out, -1) {
			list = append(list, string(m[1]))
		}
		return list
	}
	want := lines(native, `testdata/(trace/\S+\.go:\d+)`)
	if len(want) < 6 {
		t.Fatalf("unexpected output from Go:\n%s", native)
	}
	for _, dev := range []bool{false, true} {
		res, err := Compile(Config{Development: dev, SourceMaps: true}, "./testdata/trace")
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		writeResult(t, dir, res)
		out, _ := exec.Command("node", "--enable-source-maps", filepath.Join(dir, "main.js")).CombinedOutput()
		if got := lines(out, `at .*testdata/(trace/\S+\.go:\d+)`); !slices.Equal(got, want) {
			t.Errorf("development %t: got %q, want %q\n%s", dev, got, want, out)
		}
	}
}

func writeMap(t *testing.T, path, text string) {
	t.Helper()
	if text == "" {
		return
	}
	if err := os.WriteFile(path+".map", []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
