// Package errors is esgo's version of the standard library package.
package errors

import (
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

type errorString struct{ s string }

func (e *errorString) Error() string { return e.s }

func New(text string) error { return &errorString{text} }

// Join returns an error that wraps all of errs that are not nil, or nil if there
// are none.
func Join(errs ...error) error {
	var list []error
	for _, err := range errs {
		if err != nil {
			list = append(list, err)
		}
	}
	if len(list) == 0 {
		return nil
	}
	return &joinError{list}
}

type joinError struct{ errs []error }

func (e *joinError) Error() string {
	text := e.errs[0].Error()
	for _, err := range e.errs[1:] {
		text += "\n" + err.Error()
	}
	return text
}

func (e *joinError) Unwrap() []error { return e.errs }

func Unwrap(err error) error {
	if u, ok := err.(interface{ Unwrap() error }); ok {
		return u.Unwrap()
	}
	return nil
}

func Is(err, target error) bool {
	for err != nil {
		if err == target {
			return true
		}
		if x, ok := err.(interface{ Is(error) bool }); ok && x.Is(target) {
			return true
		}
		if u, ok := err.(interface{ Unwrap() []error }); ok {
			for _, err := range u.Unwrap() {
				if Is(err, target) {
					return true
				}
			}
			return false
		}
		if err = Unwrap(err); err == nil {
			return false
		}
	}
	return target == nil
}

// AsType returns nil if it finds nothing, even if E is a struct.
func AsType[E error](err error) (E, bool) {
	for err != nil {
		if e, ok := err.(E); ok {
			return e, true
		}
		if u, ok := err.(interface{ Unwrap() []error }); ok {
			for _, err := range u.Unwrap() {
				if e, ok := AsType[E](err); ok {
					return e, true
				}
			}
			break
		}
		err = Unwrap(err)
	}
	return meta.As[E](js.Null()), false
}
