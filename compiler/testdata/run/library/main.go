package main

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Item struct {
	Name  string
	Price int
	Tags  []string
}

type Store struct {
	items map[string]*Item
	order []string
	subs  []func(Item)
}

func NewStore() *Store { return &Store{items: map[string]*Item{}} }

var ErrExists = errors.New("exists")

type NotFound struct{ Name string }

func (e *NotFound) Error() string { return strconv.Itoa(len(e.Name)) + ":" + e.Name + " not found" }

func (s *Store) Subscribe(f func(Item)) (cancel func()) {
	i := len(s.subs)
	s.subs = append(s.subs, f)
	return func() { s.subs[i] = nil }
}

func (s *Store) Add(it Item) error {
	if _, ok := s.items[it.Name]; ok {
		return ErrExists
	}
	s.items[it.Name] = &it
	s.order = append(s.order, it.Name)
	for _, f := range s.subs {
		if f != nil {
			f(it)
		}
	}
	return nil
}

func (s *Store) Get(name string) (Item, error) {
	it, ok := s.items[name]
	if !ok {
		return Item{}, &NotFound{name}
	}
	return *it, nil
}

func (s *Store) Discount(percent int) {
	for _, it := range s.items {
		it.Price -= it.Price * percent / 100
	}
}

func (s *Store) Sorted(by func(a, b Item) int) []Item {
	out := make([]Item, 0, len(s.items))
	for _, name := range s.order {
		out = append(out, *s.items[name])
	}
	slices.SortFunc(out, by)
	return out
}

type byPrice struct{}

func (byPrice) compare(a, b Item) int {
	return cmp.Compare(a.Price, b.Price)
}

func retry(n int, f func(int) error) error {
	var last error
	for i := range n {
		if last = f(i); last == nil {
			return nil
		}
	}
	return last
}

func format(items []Item) string {
	var b strings.Builder
	for i, it := range items {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(it.Name + "=" + strconv.Itoa(it.Price))
		if len(it.Tags) > 0 {
			b.WriteString("[" + strings.Join(it.Tags, "|") + "]")
		}
	}
	return b.String()
}

func main() {
	s := NewStore()
	seen := 0
	cancel := s.Subscribe(func(it Item) { seen += it.Price })
	first := Item{"pear", 300, []string{"fruit"}}
	println(s.Add(first) == nil)
	first.Price = 1
	println(s.Add(first) == ErrExists)
	s.Add(Item{Name: "apple", Price: 150})
	cancel()
	s.Add(Item{Name: "fig", Price: 200})
	println(seen)
	s.Discount(10)
	got, err := s.Get("pear")
	println(got.Price, err == nil, first.Price)
	got.Price = 0
	println(format(s.Sorted(byPrice{}.compare)))
	println(format(s.Sorted(func(a, b Item) int { return strings.Index("apf", a.Name[:1]) - strings.Index("apf", b.Name[:1]) })))
	_, err = s.Get("kiwi")
	if nf, ok := errors.AsType[*NotFound](err); ok {
		println(nf.Name, err.Error())
	}
	err = retry(3, func(i int) error {
		if i < 2 {
			return errors.New("try " + strconv.Itoa(i))
		}
		return nil
	})
	println(err == nil, retry(2, func(int) error { return ErrExists }).Error())

	start := make(chan string)
	time.AfterFunc(2*time.Millisecond, func() { println("timer") })
	stopped := time.AfterFunc(time.Millisecond, func() { println("never") })
	stopped.Stop()
	go func() {
		time.Sleep(40 * time.Millisecond)
		start <- "slept"
	}()
	println(<-start)
}
