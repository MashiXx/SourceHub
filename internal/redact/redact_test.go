package redact

import (
	"strings"
	"testing"
)

func TestURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://u:p@h/r":              "https://h/r",
		"https://user:p@ss@host/x.git": "https://host/x.git",
		"https://token@host/x":         "https://host/x",
		"https://host/a@b/x.git":       "https://host/a@b/x.git",
		"git@github.com:a/b.git":       "git@github.com:a/b.git",
		"svn+ssh://me@svn.example/r":   "svn+ssh://svn.example/r",
		"no url":                       "no url",
	} {
		if got := URL(in); got != want {
			t.Errorf("URL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestText(t *testing.T) {
	for _, c := range []struct{ in, secret string }{
		{"fatal: unable to access 'https://u:p@ss@h/r.git/': 403", "p@ss"},
		{"fatal: unable to access 'https://u:p@ss@h/r.git/': 403", "u:"},
		{"remote: Authorization: Bearer abc.def", "abc.def"},
		{"> AUTHORIZATION: basic dXNlcjpwdw==", "dXNlcjpwdw=="},
		{"header bearer T0K3N sent", "T0K3N"},
		{"svn --password hunter2 up", "hunter2"},
		{"svn --password=hunter2 up", "hunter2"},
		{"-c http.extraheader=X-Token: zzz", "zzz"},
		{"token ghp_abcdefghijklmnopqrstuvwxyz0123 leaked", "ghp_abcdefghijklmnopqrstuvwxyz0123"},
		{"token github_pat_11ABCDEFG0123456789_abcdefghijkl leaked", "github_pat_11ABCDEFG0123456789_abcdefghijkl"},
	} {
		if got := Text(c.in); strings.Contains(got, c.secret) {
			t.Errorf("Text(%q) = %q still holds %q", c.in, got, c.secret)
		}
	}
	// Harmless text is untouched; --password-from-stdin is a flag, not a value.
	for _, s := range []string{
		"U    src/a@b.txt",
		"svn --password-from-stdin --username me up",
		"From https://github.com/a/b",
		"Receiving objects: 100% (10/10), done.",
	} {
		if got := Text(s); got != s {
			t.Errorf("Text(%q) = %q, want unchanged", s, got)
		}
	}
}

func TestArgs(t *testing.T) {
	in := []string{"--username", "me", "--password", "s3cret", "-c", "http.extraheader=AUTHORIZATION: bearer T", "https://u:p@h/x", "-c", "http.https://h/.extraheader=Authorization: basic Zm9v", "--password=pw2"}
	orig := append([]string(nil), in...)
	out := Args(in)
	joined := strings.Join(out, " ")
	for _, s := range []string{"s3cret", "bearer T", "u:p@", "Zm9v", "pw2"} {
		if strings.Contains(joined, s) {
			t.Errorf("Args leaked %q: %q", s, joined)
		}
	}
	if out[1] != "me" {
		t.Errorf("--username value must be kept, got %q", out[1])
	}
	if out[6] != "https://h/x" {
		t.Errorf("url = %q", out[6])
	}
	if len(out) != len(in) {
		t.Fatalf("len %d != %d", len(out), len(in))
	}
	for i := range in {
		if in[i] != orig[i] {
			t.Fatalf("Args modified its input")
		}
	}
	if got := Args([]string{"--password-from-stdin", "update"}); got[1] != "update" {
		t.Errorf("--password-from-stdin swallowed the next arg: %q", got)
	}
}

func TestTextPasswordAssignment(t *testing.T) {
	for _, s := range []string{"password=gh0_tok", "Password = gh0_tok", "PASSWORD=gh0_tok\n", "servers:global:http-proxy-password=gh0_tok"} {
		if got := Text(s); strings.Contains(got, "gh0_tok") {
			t.Errorf("Text(%q) = %q", s, got)
		}
	}
	if s := "username=me"; Text(s) != s {
		t.Errorf("username changed: %q", Text(s))
	}
}

func TestArgsConfigOptionPassword(t *testing.T) {
	in := []string{"--config-option", "servers:global:http-proxy-password=X1", "--config-option=servers:global:http-proxy-password=X2",
		"--config-option", "servers:global:http-proxy-host=proxy", "--config-option=config:auth:password-stores=", "-c", "credential.password=X3"}
	out := Args(in)
	j := strings.Join(out, " ")
	for _, s := range []string{"X1", "X2", "X3"} {
		if strings.Contains(j, s) {
			t.Errorf("Args leaked %q: %q", s, j)
		}
	}
	if out[4] != "servers:global:http-proxy-host=proxy" {
		t.Errorf("non-secret option changed: %q", out[4])
	}
	if out[1] != "servers:global:http-proxy-password="+Mask {
		t.Errorf("got %q", out[1])
	}
}
