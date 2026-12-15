package apperr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("not JSON: %q: %v", s, err)
	}
	return m
}

func TestErrorIsJSON(t *testing.T) {
	e := New("nested_repo", "path", "a/b")
	m := decode(t, e.Error())
	if m["code"] != "nested_repo" {
		t.Fatalf("code = %v", m["code"])
	}
	if p := m["params"].(map[string]any); p["path"] != "a/b" {
		t.Fatalf("params = %v", p)
	}
	if m["detail"] != "" {
		t.Fatalf("detail = %v", m["detail"])
	}
}

func TestEmptyParamsIsObject(t *testing.T) {
	m := decode(t, New("repo_not_open").Error())
	if _, ok := m["params"].(map[string]any); !ok {
		t.Fatalf("params = %#v", m["params"])
	}
}

func TestWrapKeepsCauseAndDetail(t *testing.T) {
	cause := context.Canceled
	e := Wrap("canceled", cause)
	if !errors.Is(e, context.Canceled) {
		t.Fatal("Unwrap lost the cause")
	}
	if m := decode(t, e.Error()); m["detail"] != cause.Error() {
		t.Fatalf("detail = %v", m["detail"])
	}
}

func TestIsComparesCode(t *testing.T) {
	sentinel := New("no_remote")
	other := New("no_remote").WithDetail("x")
	if !errors.Is(other, sentinel) {
		t.Fatal("same code should match")
	}
	if errors.Is(New("no_upstream"), sentinel) {
		t.Fatal("different code matched")
	}
	wrapped := fmt.Errorf("ctx: %w", other)
	if !errors.Is(wrapped, sentinel) {
		t.Fatal("wrapped should match")
	}
}

func TestAsAndCode(t *testing.T) {
	wrapped := fmt.Errorf("x: %w", New("timeout"))
	if Code(wrapped) != "timeout" {
		t.Fatalf("Code = %q", Code(wrapped))
	}
	if Code(errors.New("plain")) != "" {
		t.Fatal("plain error has a code")
	}
}

func TestPublicUnwrapsToAppError(t *testing.T) {
	inner := New("no_remote")
	if got := Public(fmt.Errorf("push: %w", inner)); got.Error() != inner.Error() {
		t.Fatalf("Public = %q", got.Error())
	}
	plain := errors.New("fatal: bad")
	if Public(plain) != plain {
		t.Fatal("plain error changed")
	}
	if Public(nil) != nil {
		t.Fatal("nil changed")
	}
}

func TestNewPanicsOnOddParams(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic")
		}
	}()
	New("x", "path")
}
