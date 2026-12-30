package main

import (
	"encoding/json/v2"

	"pkg.termer.net/esgo/compiler/testdata/run/marshal/shape"
)

type ID int

func (i ID) Next() ID { return i + 1 }

type Item struct {
	ID       ID              `json:"id"`
	Name     string          `json:"name,omitempty"`
	Hidden   string          `json:"-"`
	Dash     bool            `json:"dash-1"`
	Price    float64         `json:"price"`
	Sale     float64         `json:"sale,omitempty"`
	Old      *int            `json:"old"`
	NoOld    *int            `json:"noOld,omitempty"`
	Tags     []string        `json:"tags"`
	NoTags   []string        `json:"noTags,omitempty"`
	Parent   *Item           `json:"parent,omitempty"`
	Kids     []*Item         `json:"kids,omitempty"`
	At       shape.Point     `json:"at"`
	Lines    shape.Lines     `json:"lines,omitempty"`
	Pair     [2]int          `json:"pair"`
	Grid     [][]float64     `json:"grid,omitempty"`
	Counts   map[string]int  `json:"counts"`
	NoCounts map[string]int  `json:"noCounts,omitempty"`
	ByID     map[string]Item `json:"byID,omitempty"`
	Zero     int             `json:"zero,omitzero"`
	NilMap   map[string]int  `json:"nilMap,omitzero"`
	Inner    struct {
		A int
		B *shape.Point `json:"b"`
	} `json:"inner"`
	private int
}

type Point = shape.Point

func show(data []byte, err error) {
	if err != nil {
		println("error")
		return
	}
	println(string(data))
}

type Box[T any] struct{ V T }

func encode[T any](v T) string {
	data, err := json.Marshal(v)
	if err != nil {
		return "error"
	}
	return string(data)
}

func encodeList[T any](v ...T) string {
	return encode(v) + encode(map[string]T{"first": v[0]}) + encode(&v[0])
}

type Note struct {
	Text   string
	Points []Point `json:"points,omitempty"`
	Next   *Note
}

// Empty has fields that are left out, depending on their JSON.
type Empty struct {
	Zero    int               `json:"zero,omitempty"`
	Off     bool              `json:"off,omitempty"`
	Both    int               `json:"both,omitempty,omitzero"`
	Text    string            `json:"text,omitempty"`
	PText   *string           `json:"pText,omitempty"`
	PInt    *int              `json:"pInt,omitempty"`
	List    []int             `json:"list,omitempty"`
	PList   *[]int            `json:"pList,omitempty"`
	Map     map[string]int    `json:"map,omitempty"`
	PMap    *map[string]int   `json:"pMap,omitempty"`
	Array   [1]int            `json:"array,omitempty"`
	None    [0]int            `json:"none,omitempty"`
	Nothing struct{}          `json:"nothing,omitempty"`
	Inner   Optional          `json:"inner,omitempty"`
	PInner  *Optional         `json:"pInner,omitempty"`
	Point   Point             `json:"point,omitempty"`
	PPoint  *Point            `json:"pPoint,omitempty"`
	PP      **Point           `json:"pp,omitempty"`
	Nested  map[string][]*int `json:"nested,omitempty"`
}

type Optional struct {
	A string `json:"a,omitempty"`
	B int    `json:"b,omitzero"`
}

func empties() {
	text, n, list, m, p := "", 0, []int{}, map[string]int{}, (*Point)(nil)
	show(json.Marshal(Empty{}))
	show(json.Marshal(Empty{PText: &text, PInt: &n, List: list, PList: &list, Map: m, PMap: &m, PInner: &Optional{}, PPoint: &Point{}, PP: &p}))
	text, n, p = "t", 1, &Point{}
	list = append(list, 0)
	m["k"] = 0
	show(json.Marshal(Empty{Zero: 1, Off: true, Both: 1, Text: "t", PText: &text, PInt: &n, List: list, PList: &list, Map: m, PMap: &m, Inner: Optional{B: 1}, PInner: &Optional{A: "a"}, PP: &p, Nested: map[string][]*int{"a": nil}}))
	var none map[string]int
	show(json.Marshal(none))
	show(json.Marshal(&none))
	show(json.Marshal(map[int][]string{2: nil}))
}

type cycle struct{ Next *cycle }

func arg() *Item {
	println("once")
	return &Item{Tags: []string{}}
}

func main() {
	old := 4
	item := Item{
		ID: 7, Name: "a <b> & \"c\" \u2028 é 😀 \x01\n\b", Hidden: "no", Dash: true, Price: 1.5, Old: &old,
		Tags: []string{"x", "y"}, Kids: []*Item{{ID: 8, Tags: []string{}}, nil},
		At: Point{X: 1e21, Y: 1e-7}, Lines: shape.Lines{{X: 1}}, Pair: [2]int{1, 2}, Grid: [][]float64{{1, 2.5}, {}},
		Counts: map[string]int{"n": 1}, ByID: map[string]Item{"3": {Tags: []string{}}},
	}
	item.Inner.B = &Point{X: 2}
	show(json.Marshal(item))
	show(json.Marshal(&item))
	show(json.Marshal(arg()))
	show(json.Marshal([]Item{}))
	show(json.Marshal("</script>"))
	show(json.Marshal(3))
	show(json.Marshal(item.ID))
	show(json.Marshal(true))
	show(json.Marshal(map[int]bool{4: true}))
	show(json.Marshal(map[string][]Point{"p": {{Y: 3}}}))
	show(json.Marshal(struct {
		Query string `json:"q"`
		N     int
	}{"x", 2}))
	zero := 0.0
	show(json.Marshal(zero / zero))
	show(json.Marshal(Item{Price: 1 / zero}))
	var none *Item
	show(json.Marshal(none))
	c := &cycle{}
	show(json.Marshal(c))
	c.Next = c
	show(json.Marshal(c))

	println(encode(item.At), encode(5), encode([]*Point{nil}), encode(Box[int]{}.V), encodeList("a", "b"), encodeList(&Point{X: 1}), encodeList(1.5))

	empties()

	data, _ := json.Marshal(Note{Text: item.Name, Points: []Point{{X: 1}}, Next: &Note{Text: "2"}})
	var back Note
	println(json.Unmarshal(data, &back) == nil, back.Text == item.Name, back.Points[0].X, back.Next.Text, back.Next.Next == nil)
}
