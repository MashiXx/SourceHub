package fsx

import (
	"runtime"
	"testing"
)

func withCaseInsensitive(t *testing.T, v bool) {
	t.Helper()
	old := CaseInsensitive
	CaseInsensitive = func(string) bool { return v }
	t.Cleanup(func() { CaseInsensitive = old })
}

func TestPathKeyCaseSensitiveVolume(t *testing.T) {
	withCaseInsensitive(t, false)
	if SamePath("/r/Foo", "/r/foo") || PathKey("/r/Foo") == PathKey("/r/foo") {
		t.Fatal("case-distinct paths must be distinct on a case-sensitive volume")
	}
	if !SamePath("/r/Foo/", "/r/Foo") {
		t.Fatal("trailing separator must not matter")
	}
}

func TestPathKeyCaseInsensitiveVolume(t *testing.T) {
	withCaseInsensitive(t, true)
	if !SamePath("/r/Foo", "/r/foo") {
		t.Fatal("case-only difference must be the same path on a case-insensitive volume")
	}
}

func TestProbeMatchesPlatform(t *testing.T) {
	got := probeCaseInsensitive(t.TempDir())
	if runtime.GOOS == "windows" && !got {
		t.Fatal("Windows is case-insensitive")
	}
	if runtime.GOOS == "linux" && got {
		t.Log("case-insensitive volume on linux (unusual but possible)")
	}
}
