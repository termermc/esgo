package main

import (
	"encoding/json"

	"pkg.termer.net/esgo/compiler/testdata/run/marshalv1/shape"
)

type ID int

func (i ID) Next() ID { return i + 1 }

type Item struct {
	ID       ID              `json:"id"`
	Name     string          `json:"name,omitempty"`
	Hidden   string          `json:"-"`
	Dash     bool            `json:"-,"`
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
		println("error", string(data) == "")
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

	data, _ := json.Marshal(Note{Text: item.Name, Points: []Point{{X: 1}}, Next: &Note{Text: "2"}})
	var back Note
	println(json.Unmarshal(data, &back) == nil, back.Text == item.Name, back.Points[0].X, back.Next.Text, back.Next.Next == nil)
}
