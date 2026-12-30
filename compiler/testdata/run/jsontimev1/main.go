// Command jsontimev1 decodes and encodes times as JSON.
package main

import (
	"encoding/json"
	"time"
)

type Post struct {
	Title   string
	Created time.Time            `json:"created"`
	Edited  *time.Time           `json:"edited"`
	Deleted time.Time            `json:"deleted,omitzero"`
	Empty   time.Time            `json:"empty,omitempty"`
	Views   []time.Time          `json:"views"`
	ByName  map[string]time.Time `json:"byName"`
	Pair    [2]time.Time         `json:"pair"`
	Took    time.Duration        `json:"took"`
}

func decode[T any](text string) (T, error) {
	var v T
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		return v, err
	}
	return v, nil
}

func encode[T any](v T) string {
	data, err := json.Marshal(v)
	if err != nil {
		return "error"
	}
	return string(data)
}

func main() {
	const text = `{"created":"2026-12-30T16:08:10.123-05:00","edited":"2026-12-30T21:08:10Z","views":["1969-12-31T23:59:59.5Z"],
		"byName":{"a":"0001-01-01T00:00:00Z"},"pair":["2000-02-29T00:00:00+05:30"],"took":1500000000}`
	var p Post
	println(json.Unmarshal([]byte(text), &p) == nil)
	println(p.Created.UnixMilli(), p.Edited.Unix(), p.Deleted.IsZero(), len(p.Views), p.Views[0].UnixMilli())
	println(p.ByName["a"].IsZero(), p.Pair[0].Unix(), p.Pair[1].IsZero(), p.Took == 1500*time.Millisecond)

	// Both sides must read what the other writes.
	var back Post
	data, err := json.Marshal(p)
	println(err == nil, json.Unmarshal(data, &back) == nil)
	println(back.Created.Equal(p.Created), back.Edited.Equal(*p.Edited), back.Deleted.IsZero(), back.Views[0].Equal(p.Views[0]), back.ByName["a"].IsZero())
	var keys map[string]*int
	println(json.Unmarshal([]byte(`{"a":null}`), &keys) == nil, len(keys))
	omitted, _ := json.Marshal(struct {
		At time.Time `json:"at,omitzero"`
	}{})
	println(string(omitted))

	println(json.Unmarshal([]byte(`{"created":null,"edited":null}`), &p) == nil, p.Created.IsZero(), p.Edited == nil)

	t := p.Created
	before := t
	println(json.Unmarshal([]byte(`"2020-01-02T03:04:05Z"`), &t) == nil, t.Unix(), before.Unix())
	one, err := decode[time.Time](`"2020-01-02T03:04:05.678Z"`)
	println(one.UnixMilli(), err == nil, encode(one), encode([]*time.Time{nil}))
	list, err := decode[[]time.Time](`["2020-01-02T03:04:05Z"]`)
	println(len(list), list[0].Unix(), err == nil)
	println(encode(time.UnixMilli(1577934245678).Equal(one)))
}
