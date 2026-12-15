// Package apperr defines the structured errors the backend returns to the
// frontend. Error() is a JSON string
//
//	{"code":"<snake_case>","params":{...},"detail":"<raw text>"}
//
// that the frontend translates with t("err.<code>", params) (see
// frontend/src/lib/i18n/error-messages.ts). Raw git failures are not apperr
// values: they stay plain text.
package apperr

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Error is a known application error identified by Code.
type Error struct {
	Code   string
	Params map[string]any
	Detail string // raw text for the user (e.g. git stderr); may be empty
	Err    error  // cause, for errors.Is/As; not serialized
}

// New returns an Error with params given as key/value pairs.
func New(code string, kv ...any) *Error {
	if len(kv)%2 != 0 {
		panic("apperr.New: odd number of params")
	}
	e := &Error{Code: code}
	if len(kv) > 0 {
		e.Params = make(map[string]any, len(kv)/2)
		for i := 0; i < len(kv); i += 2 {
			e.Params[fmt.Sprint(kv[i])] = kv[i+1]
		}
	}
	return e
}

// Wrap returns an Error caused by err, with err's text as Detail.
func Wrap(code string, err error, kv ...any) *Error {
	e := New(code, kv...)
	e.Err = err
	if err != nil {
		e.Detail = err.Error()
	}
	return e
}

// WithDetail returns a copy of e with Detail set.
func (e *Error) WithDetail(detail string) *Error {
	c := *e
	c.Detail = detail
	return &c
}

type wire struct {
	Code   string         `json:"code"`
	Params map[string]any `json:"params"`
	Detail string         `json:"detail"`
}

func (e *Error) Error() string {
	p := e.Params
	if p == nil {
		p = map[string]any{}
	}
	b, err := json.Marshal(wire{Code: e.Code, Params: p, Detail: e.Detail})
	if err != nil { // unmarshalable param: drop params rather than fail
		b, _ = json.Marshal(wire{Code: e.Code, Params: map[string]any{}, Detail: e.Detail})
	}
	return string(b)
}

func (e *Error) Unwrap() error { return e.Err }

// Is matches any *Error with the same Code, so sentinels survive copies
// (WithDetail) and re-creation.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

// Code returns the code of the first *Error in err's chain, or "".
func Code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// Public returns the error to hand to the frontend: the first *Error in err's
// chain (so wrapping never corrupts the JSON), else err unchanged.
func Public(err error) error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return err
}
