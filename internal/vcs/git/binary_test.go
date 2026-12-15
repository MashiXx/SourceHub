package git

import (
	"errors"
	"strings"
	"testing"
)

func TestParseGitVersion(t *testing.T) {
	cases := []struct {
		in           string
		major, minor int
		ok           bool
	}{
		{"git version 2.45.1.windows.1\n", 2, 45, true},
		{"git version 2.29.0", 2, 29, true},
		{"garbage", 0, 0, false},
	}
	for _, c := range cases {
		ma, mi, ok := parseGitVersion(c.in)
		if ma != c.major || mi != c.minor || ok != c.ok {
			t.Errorf("%q → %d %d %v", c.in, ma, mi, ok)
		}
	}
}

func TestFindGitTooOld(t *testing.T) {
	oldV, oldL := versionOf, lookPath
	defer func() { versionOf, lookPath = oldV, oldL }()
	lookPath = func(string) (string, error) { return "git", nil }
	versionOf = func(string) (string, error) { return "git version 2.29.2", nil }
	if _, _, err := FindGit(); !errors.Is(err, ErrGitTooOld) {
		t.Fatalf("got %v", err)
	}
}

func TestFindGitNotFound(t *testing.T) {
	oldL := lookPath
	defer func() { lookPath = oldL }()
	lookPath = func(string) (string, error) { return "", errors.New("nope") }
	if _, _, err := FindGit(); !errors.Is(err, ErrGitNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestVersionOfRealGit(t *testing.T) {
	path, err := lookPath("git")
	if err != nil {
		t.Skip("git not on PATH")
	}
	out, err := versionOf(path)
	if err != nil || !strings.HasPrefix(out, "git version") {
		t.Fatalf("versionOf = %q, %v", out, err)
	}
}
