// Command clock tests times and durations.
package main

import (
	"strings"
	"sync"
	"time"
)

type event struct {
	name string
	at   time.Time
}

type clock struct{ last *time.Time }

func zero[T any]() T {
	var x T
	return x
}

type comparer interface{ Compare(time.Time) int }

type stringer interface{ String() string }

var never time.Time

func main() {
	t := time.UnixMilli(1782909000123)
	println(t.Unix(), t.UnixMilli(), t.UnixMicro())
	println(t == time.Unix(1782909000, 123e6), t.Equal(time.UnixMicro(1782909000123000)))
	u := t.Add(90 * time.Second)
	println(t.Before(u), t.After(u), u.Compare(t), t.Compare(u), t.Compare(t))
	println(u.Sub(t).String(), t.Sub(u).Seconds(), int64(u.Sub(t)))
	println(t.Add(1500*time.Microsecond).UnixMilli(), t.Add(1500*time.Microsecond).UnixMicro())

	old := time.UnixMilli(-1)
	println(old.Unix(), old.UnixMilli(), old.UnixMicro(), old.UnixNano())

	// Every way to get the zero value.
	var e event
	list := make([]time.Time, 2)
	c := make(chan time.Time)
	close(c)
	println(never.IsZero(), time.Time{}.IsZero(), e.at.IsZero(), list[1].IsZero(), (<-c).IsZero(), zero[time.Time]().IsZero(), new(time.Time).IsZero(), map[string]time.Time{}["x"].IsZero(), event{name: "x"}.at.IsZero())
	println(never.Unix(), never == time.Time{}, time.UnixMilli(0).IsZero(), t.IsZero(), time.Unix(0, 0).Unix())
	println(time.Since(never) > 100*365*24*time.Hour)

	seen := map[time.Time]string{t: "t"}
	println(seen[time.UnixMilli(1782909000123)], len(seen[u]))
	k := clock{&t}
	*k.last = k.last.Add(time.Second)
	println(t.UnixMilli())
	var cmp comparer = t
	println(cmp.Compare(u))
	copied := e
	copied.at = t
	println(e.at.IsZero(), copied.at.IsZero())

	start := time.Now()
	time.Sleep(20 * time.Millisecond)
	took := time.Since(start)
	println(took >= 15*time.Millisecond, took < 10*time.Second, time.Until(start) < 0, start.UnixNano() > 1e18)

	for _, d := range []time.Duration{0, 1, 999, 1500, 2 * time.Millisecond, 1234567, time.Second, 90 * time.Second, 3600 * time.Second, 5*time.Hour + 3*time.Minute + 1500*time.Millisecond, -time.Minute, -1500 * time.Millisecond} {
		println(d.String(), d.Nanoseconds(), d.Microseconds(), d.Milliseconds(), d.Abs().String(), d.Round(time.Second).String(), d.Truncate(time.Second).String(), d.Round(0).String())
	}
	println((90*time.Minute).Hours() == 1.5, (90*time.Second).Minutes() == 1.5)
	var s stringer = 3 * time.Second
	println(s.String())

	// Literals of other types whose fields differ from Go's.
	b := strings.Builder{}
	b.WriteString("built")
	println(b.String())
	once := sync.Once{}
	once.Do(func() { println("once") })
	pool := sync.Pool{New: func() any { return "new" }}
	println(pool.Get().(string))
}
