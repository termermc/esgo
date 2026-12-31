// Package shape has types with JSON methods for another package.
package shape

import (
	"encoding/json/v2"
	"errors"
	"strings"
)

// Shape is a union: its JSON says which kind it is.
type Shape struct {
	Circle *Circle
	Square *Square
}

type Circle struct {
	Radius float64 `json:"radius"`
}

type Square struct {
	Side float64 `json:"side"`
}

var ErrEmpty = errors.New("empty shape")

func (s Shape) MarshalJSON() ([]byte, error) {
	switch {
	case s.Circle != nil:
		return json.Marshal(struct {
			Kind string  `json:"kind"`
			Data *Circle `json:"data"`
		}{"circle", s.Circle})
	case s.Square != nil:
		return json.Marshal(struct {
			Kind string  `json:"kind"`
			Data *Square `json:"data"`
		}{"square", s.Square})
	}
	return nil, ErrEmpty
}

func (s *Shape) UnmarshalJSON(data []byte) error {
	var kind struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(data, &kind); err != nil {
		return err
	}
	*s = Shape{}
	if kind.Kind == "circle" {
		var v struct {
			Data *Circle `json:"data"`
		}
		err := json.Unmarshal(data, &v)
		s.Circle = v.Data
		return err
	}
	if kind.Kind == "square" {
		var v struct {
			Data *Square `json:"data"`
		}
		err := json.Unmarshal(data, &v)
		s.Square = v.Data
		return err
	}
	return ErrEmpty
}

// List is encoded as one string.
type List []string

func (l List) MarshalJSON() ([]byte, error) { return json.Marshal(strings.Join(l, " ")) }

func (l *List) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return err
	}
	*l = strings.Fields(text)
	return nil
}
