package svn

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/execx"
	"sourcehub/internal/vcs"
)

const statusFixture = `<?xml version="1.0" encoding="UTF-8"?>
<status>
<target path=".">
<entry path="a.txt"><wc-status props="none" item="modified" revision="2"><commit revision="2"><author>x</author></commit></wc-status></entry>
<entry path="b.txt"><wc-status item="missing" revision="2" props="none"></wc-status></entry>
<entry path="gone.txt"><wc-status item="deleted" revision="2" props="none"></wc-status></entry>
<entry path="thư mục\tệp mới.txt"><wc-status props="none" item="unversioned"></wc-status></entry>
<entry path="added.txt"><wc-status props="none" item="added" revision="-1"></wc-status></entry>
<entry path="rep.txt"><wc-status props="none" item="replaced" revision="2"></wc-status></entry>
<entry path="c.txt"><wc-status props="none" item="conflicted" revision="4"></wc-status></entry>
<entry path="p.txt"><wc-status props="conflicted" item="normal" revision="4"></wc-status></entry>
<entry path="t.txt"><wc-status props="none" item="normal" tree-conflicted="true" revision="4"></wc-status></entry>
<entry path="pm.txt"><wc-status props="modified" item="normal" revision="4"></wc-status></entry>
<entry path="ob.txt"><wc-status props="none" item="obstructed" revision="4"></wc-status></entry>
<entry path="ext"><wc-status props="none" item="external"></wc-status></entry>
<entry path="old.txt"><wc-status props="none" item="deleted" moved-to="new.txt" revision="4"></wc-status></entry>
<entry path="new.txt"><wc-status props="none" item="added" copied="true" moved-from="old.txt" revision="-1"></wc-status><future-element/></entry>
<entry path="."><wc-status props="modified" item="normal" revision="4"></wc-status></entry>
</target>
</status>`

func TestParseStatusAndMapping(t *testing.T) {
	entries, err := parseStatus([]byte(statusFixture))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]vcs.FileChange{}
	for _, c := range changes(entries) {
		got[c.Path] = c
	}
	want := map[string]vcs.FileChange{
		"a.txt":               {Path: "a.txt", Kind: vcs.Modified},
		"b.txt":               {Path: "b.txt", Kind: vcs.Deleted},
		"gone.txt":            {Path: "gone.txt", Kind: vcs.Deleted},
		"thư mục/tệp mới.txt": {Path: "thư mục/tệp mới.txt", Kind: vcs.Untracked},
		"added.txt":           {Path: "added.txt", Kind: vcs.Added},
		"rep.txt":             {Path: "rep.txt", Kind: vcs.Modified},
		"c.txt":               {Path: "c.txt", Kind: vcs.Conflicted},
		"p.txt":               {Path: "p.txt", Kind: vcs.Conflicted},
		"t.txt":               {Path: "t.txt", Kind: vcs.Conflicted},
		"pm.txt":              {Path: "pm.txt", Kind: vcs.Modified},
		"ob.txt":              {Path: "ob.txt", Kind: vcs.Conflicted},
		"new.txt":             {Path: "new.txt", OldPath: "old.txt", Kind: vcs.Renamed},
		".":                   {Path: ".", Kind: vcs.Modified},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestParseStatusRepos(t *testing.T) {
	x := `<status><target path="."><entry path="a.txt"><wc-status item="modified" props="none"/>
<repos-status item="modified" props="none"/></entry>
<entry path="b.txt"><wc-status item="normal" props="none"/><repos-status item="none" props="modified"/></entry>
<entry path="c.txt"><wc-status item="modified" props="none"/></entry>
<against revision="4"/></target></status>`
	e, err := parseStatus([]byte(x))
	if err != nil {
		t.Fatal(err)
	}
	if !e[0].ReposChanged || !e[1].ReposChanged || e[2].ReposChanged {
		t.Fatalf("%+v", e)
	}
}

func TestParseBadXML(t *testing.T) {
	_, err := parseStatus([]byte("<status><target"))
	if apperr.Code(err) != "svn_bad_output" {
		t.Fatalf("err = %v", err)
	}
}

func TestBranchName(t *testing.T) {
	for _, tc := range []struct{ rel, want, base string }{
		{"^/trunk", "trunk", ""},
		{"^/trunk/src/sub", "trunk", ""},
		{"^/branches/feature-x", "feature-x", ""},
		{"^/branches/feature-x/src", "feature-x", ""},
		{"^/tags/v1", "tags/v1", ""},
		{"^/proj/trunk", "trunk", "/proj"},
		{"^/proj/branches/b%20c/x", "b c", "/proj"},
		{"^/random/dir", "^/random/dir", ""},
		{"^/branches", "^/branches", ""},
		{"^/", "^/", ""},
	} {
		got, l := branchName(tc.rel)
		if got != tc.want || l.Base != tc.base {
			t.Errorf("branchName(%q) = %q (base %q), want %q (base %q)", tc.rel, got, l.Base, tc.want, tc.base)
		}
	}
}

func TestParseLogAndMessage(t *testing.T) {
	x := `<?xml version="1.0"?><log><logentry revision="2"><author>mashi</author>
<date>2026-12-15T15:12:25.803018Z</date><msg>first
body line

more</msg></logentry><logentry revision="1"><date>2026-12-15T15:00:00.000000Z</date></logentry></log>`
	e, err := parseLog([]byte(x))
	if err != nil {
		t.Fatal(err)
	}
	if len(e) != 2 || e[0].Revision != 2 || e[1].Author != "" {
		t.Fatalf("%+v", e)
	}
	c := toCommit(e[0])
	if c.Hash != "2" || c.ShortHash != "r2" || c.Subject != "first" || c.Body != "body line\n\nmore" || c.Author != "mashi" || c.Time != 1797347545 {
		t.Fatalf("%+v", c)
	}
}

func TestChangedPaths(t *testing.T) {
	paths := []xLogPath{
		{Action: "D", Kind: "file", Path: "/trunk/old.txt"},
		{Action: "A", Kind: "file", Path: "/trunk/new.txt", CopyFromPath: "/trunk/old.txt", CopyFromRev: 3},
		{Action: "M", Kind: "file", Path: "/trunk/src/a.go"},
		{Action: "A", Kind: "dir", Path: "/trunk/d"},
		{Action: "A", Kind: "file", Path: "/trunk/d/x.txt"},
		{Action: "D", Kind: "dir", Path: "/trunk/gone"},
		{Action: "R", Kind: "file", Path: "/trunk/r.txt"},
		{Action: "A", Kind: "dir", Path: "/branches/b", CopyFromPath: "/trunk", CopyFromRev: 2},
		{Action: "M", Kind: "dir", Path: "/trunk"},
		{Action: "A", Kind: "file", Path: "/trunk/cp.txt", CopyFromPath: "/trunk/src/a.go"},
	}
	got := changedPaths(paths, "/trunk")
	want := []vcs.FileChange{
		{Path: "^/branches/b", OldPath: ".", Kind: vcs.Copied},
		{Path: "cp.txt", OldPath: "src/a.go", Kind: vcs.Copied},
		{Path: "d/x.txt", Kind: vcs.Added},
		{Path: "gone", Kind: vcs.Deleted},
		{Path: "new.txt", OldPath: "old.txt", Kind: vcs.Renamed},
		{Path: "r.txt", Kind: vcs.Modified},
		{Path: "src/a.go", Kind: vcs.Modified},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
	if p := mapRepoPath("/x/y", ""); p != "x/y" {
		t.Fatal(p)
	}
	if p := wcPrefix("^/th%C6%B0%20m%E1%BB%A5c"); p != "/thư mục" {
		t.Fatal(p)
	}
}

func TestParseList(t *testing.T) {
	x := `<lists><list path="file:///r/tags"><entry kind="dir"><name>v1</name><commit revision="3"><author>a</author></commit></entry>
<entry kind="file"><name>f.bin</name><size>12345</size><commit revision="5"/></entry></list></lists>`
	e, err := parseList([]byte(x))
	if err != nil {
		t.Fatal(err)
	}
	if len(e) != 2 || e[0].Name != "v1" || e[0].Commit.Revision != 3 || e[1].size() != 12345 {
		t.Fatalf("%+v", e)
	}
}

func TestParseVersion(t *testing.T) {
	for _, tc := range []struct {
		s        string
		maj, min int
		ok       bool
	}{{"1.14.2\n", 1, 14, true}, {"1.8.0-SlikSvn", 1, 8, true}, {"1.7", 1, 7, true}, {"x", 0, 0, false}} {
		a, b, ok := parseVersion(tc.s)
		if a != tc.maj || b != tc.min || ok != tc.ok {
			t.Errorf("%q → %d %d %v", tc.s, a, b, ok)
		}
	}
}

// stubFind replaces FindSVN's environment: no fallback folders exist unless
// listed in files; executable is C:\App\SourceHub.exe.
func stubFind(t *testing.T, env map[string]string, files ...string) {
	t.Helper()
	oldLook, oldVer, oldStat, oldEnv, oldExe := lookPath, versionOf, statFile, getenv, executable
	t.Cleanup(func() { lookPath, versionOf, statFile, getenv, executable = oldLook, oldVer, oldStat, oldEnv, oldExe })
	getenv = func(k string) string { return env[k] }
	executable = func() (string, error) { return filepath.Join(`C:\App`, "SourceHub.exe"), nil }
	statFile = func(p string) (os.FileInfo, error) {
		for _, f := range files {
			if p == f {
				return os.Stat(os.Args[0]) // any regular file
			}
		}
		return nil, os.ErrNotExist
	}
}

func TestFindSVNVersionCheck(t *testing.T) {
	stubFind(t, nil)
	lookPath = func(string) (string, error) { return `C:\svn\svn.exe`, nil }
	versionOf = func(string) (string, error) { return "1.7.22\n", nil }
	if _, v, err := FindSVN(); apperr.Code(err) != "svn_too_old" || v != "1.7.22" {
		t.Fatalf("%v %v", v, err)
	}
	versionOf = func(string) (string, error) { return "1.14.2\n", nil }
	if p, v, err := FindSVN(); err != nil || v != "1.14.2" || p == "" {
		t.Fatalf("%v %v %v", p, v, err)
	}
	lookPath = func(string) (string, error) { return "", errors.New("nope") }
	if _, _, err := FindSVN(); !errors.Is(err, ErrSVNNotFound) {
		t.Fatal(err)
	}
}

func TestMimeIsBinary(t *testing.T) {
	for m, want := range map[string]bool{
		"": false, "text/plain": false, "application/octet-stream\n": true,
		"image/png": true, "image/x-xbitmap": false, "Text/HTML": false,
	} {
		if mimeIsBinary(m) != want {
			t.Errorf("%q", m)
		}
	}
}

func TestClassify(t *testing.T) {
	ctx := context.Background()
	auth := &execx.CmdError{ExitCode: 1, Stderr: "svn: E170013: Unable to connect to a repository at URL 'https://x'\nsvn: E215004: No more credentials or we tried too many times.\nAuthentication failed"}
	if err := classify(ctx, auth, "https://x"); apperr.Code(err) != "svn_auth_required" {
		t.Fatal(err)
	}
	var ae *apperr.Error
	if !errors.As(classify(ctx, auth, "https://x"), &ae) || ae.Params["url"] != "https://x" {
		t.Fatal(ae)
	}
	e1 := &execx.CmdError{ExitCode: 1, Stderr: "svn: E170001: Authentication required for '<https://x:443> VisualSVN'"}
	if apperr.Code(classify(ctx, e1, "u")) != "svn_auth_required" {
		t.Fatal("E170001")
	}
	e2 := &execx.CmdError{ExitCode: 1, Stderr: "svn: E170013: Unable to connect\nsvn: E000000: Server sent unexpected return value (403 Forbidden) ... authorization failed"}
	if apperr.Code(classify(ctx, e2, "u")) != "svn_auth_required" {
		t.Fatal("E170013 authorization")
	}
	cert := &execx.CmdError{ExitCode: 1, Stderr: "svn: E230001: Server SSL certificate verification failed: issuer is not trusted"}
	if apperr.Code(classify(ctx, cert, "u")) != "svn_cert_untrusted" {
		t.Fatal("cert")
	}
	other := &execx.CmdError{ExitCode: 1, Stderr: "svn: E155007: not a working copy"}
	if classify(ctx, other, "u") != error(other) {
		t.Fatal("other changed")
	}
}

func TestScrubber(t *testing.T) {
	s := scrubber{"s3cr3t!"}
	ce := &execx.CmdError{Args: []string{"update", "--username", "bob", "--password", "s3cr3t!"}, ExitCode: 1}
	err := s.err(ce)
	if strings.Contains(err.Error(), "s3cr3t!") {
		t.Fatalf("leak: %v", err)
	}
	if !strings.Contains(ce.Error(), "s3cr3t!") {
		t.Fatal("fixture should contain the secret (original untouched)")
	}
	ce2 := &execx.CmdError{Stderr: "bad password s3cr3t! here", ExitCode: 1}
	wrapped := classify(context.Background(), s.err(ce2), "u")
	if strings.Contains(wrapped.Error(), "s3cr3t!") {
		t.Fatal(wrapped)
	}
	ae := apperr.Wrap("x", errors.New("s3cr3t!"), "p", "s3cr3t!")
	if strings.Contains(s.err(ae).Error(), "s3cr3t!") {
		t.Fatal("apperr leak")
	}
	if strings.Contains(s.err(errors.New("a s3cr3t!")).Error(), "s3cr3t!") {
		t.Fatal("plain leak")
	}
}

func TestFindSVNFallbacks(t *testing.T) {
	ext := "svn"
	if runtime.GOOS == "windows" {
		ext = "svn.exe"
	}
	pf, pf86 := `C:\PF`, `C:\PF86`
	tortoise := filepath.Join(pf, "TortoiseSVN", "bin", ext)
	slik86 := filepath.Join(pf86, "SlikSvn", "bin", ext)
	bundled := filepath.Join(`C:\App`, "svn", "bin", ext)
	env := map[string]string{"ProgramFiles": pf, "ProgramFiles(x86)": pf86}

	// PATH wins when it is good.
	stubFind(t, env, tortoise, bundled)
	lookPath = func(string) (string, error) { return `C:\onpath\svn.exe`, nil }
	versionOf = func(string) (string, error) { return "1.14.2", nil }
	if p, _, err := FindSVN(); err != nil || p != `C:\onpath\svn.exe` {
		t.Fatalf("PATH: %v %v", p, err)
	}
	// Not on PATH: Program Files folders, in order.
	lookPath = func(string) (string, error) { return "", errors.New("nope") }
	if p, _, err := FindSVN(); err != nil || p != tortoise {
		t.Fatalf("tortoise: %v %v", p, err)
	}
	stubFind(t, env, slik86, bundled)
	lookPath = func(string) (string, error) { return "", errors.New("nope") }
	versionOf = func(string) (string, error) { return "1.14.2", nil }
	if p, _, err := FindSVN(); err != nil || p != slik86 {
		t.Fatalf("slik x86: %v %v", p, err)
	}
	// Bundled last; a too-old PATH svn falls through to a good one.
	stubFind(t, env, bundled)
	lookPath = func(string) (string, error) { return `C:\old\svn.exe`, nil }
	versionOf = func(p string) (string, error) {
		if p == `C:\old\svn.exe` {
			return "1.7.0", nil
		}
		return "1.14.2", nil
	}
	if p, _, err := FindSVN(); err != nil || p != bundled {
		t.Fatalf("bundled: %v %v", p, err)
	}
	// Only the too-old one: its error.
	stubFind(t, env)
	lookPath = func(string) (string, error) { return `C:\old\svn.exe`, nil }
	versionOf = func(string) (string, error) { return "1.7.0", nil }
	if p, _, err := FindSVN(); apperr.Code(err) != "svn_too_old" || p != `C:\old\svn.exe` {
		t.Fatalf("too old: %v %v", p, err)
	}
	// Nothing anywhere.
	stubFind(t, env)
	lookPath = func(string) (string, error) { return "", errors.New("nope") }
	if _, _, err := FindSVN(); !errors.Is(err, ErrSVNNotFound) {
		t.Fatal(err)
	}
}

func TestStdinPasswordOK(t *testing.T) {
	old := versionOf
	t.Cleanup(func() { versionOf = old })
	versionOf = func(p string) (string, error) {
		switch p {
		case "v19":
			return "1.9.7\n", nil
		case "v110":
			return "1.10.0\n", nil
		}
		return "", errors.New("broken")
	}
	if stdinPasswordOK("v19") || !stdinPasswordOK("v110") || stdinPasswordOK("broken") {
		t.Fatal("version gate")
	}
	for v, want := range map[string]bool{"1.8.19": false, "1.9.7": false, "1.10.0": true, "1.14.2\n": true, "2.0": true, "x": false, "": false} {
		if got := StdinPasswordSupported(v); got != want {
			t.Errorf("StdinPasswordSupported(%q) = %v", v, got)
		}
	}
}

func TestCmdArgs(t *testing.T) {
	c := credentials{user: "bob", pass: "pw"}
	got, in := cmdArgs(true, c, []string{"update"})
	want := []string{"update", "--non-interactive", "--username", "bob", "--password", "pw"}
	if !reflect.DeepEqual(got, want) || in != nil {
		t.Fatal(got, in)
	}
	c.stdin = true
	got, in = cmdArgs(true, c, []string{"update"})
	want = []string{"update", "--non-interactive", "--username", "bob", "--password-from-stdin"}
	if !reflect.DeepEqual(got, want) || string(in) != "pw\n" {
		t.Fatal(got, in)
	}
	if got, in := cmdArgs(false, c, []string{"status"}); !reflect.DeepEqual(got, []string{"status", "--non-interactive"}) || in != nil {
		t.Fatal(got)
	}
	if got, in := cmdArgs(true, credentials{}, []string{"log"}); !reflect.DeepEqual(got, []string{"log", "--non-interactive"}) || in != nil {
		t.Fatal(got)
	}
}

func TestSelectionHelpers(t *testing.T) {
	sel := map[string]bool{"dir": true, "stale.txt": true, "a.txt": true}
	all := []vcs.FileChange{{Path: "a.txt"}, {Path: "dir"}, {Path: "dir/x"}, {Path: "dir/y/z"}, {Path: "dirx"}, {Path: "b"}}
	st, un := splitSelection(sel, all)
	// Exact rows: selecting "dir" does not select dir/x or dir/y/z.
	if len(st) != 2 || len(un) != 4 || !st[0].Staged || st[0].Path != "a.txt" || st[1].Path != "dir" {
		t.Fatalf("%+v %+v", st, un)
	}
	if !sel["stale.txt"] {
		t.Fatal("splitSelection must not mutate the selection")
	}
	pruneSelection(sel, all)
	if sel["stale.txt"] || !sel["dir"] || !sel["a.txt"] {
		t.Fatalf("selection %v", sel)
	}
}

func TestCommitTargets(t *testing.T) {
	entries := []statusEntry{
		{Path: "n1", Item: "added"}, {Path: "n1/n2", Item: "added"}, {Path: "n1/n2/f.txt", Item: "added"},
		{Path: "del", Item: "deleted"}, {Path: "other", Item: "added"}, {Path: "un", Item: "unversioned"},
		{Path: "new.txt", Item: "added", MovedFrom: "old.txt"}, {Path: "old.txt", Item: "deleted", MovedTo: "new.txt"},
		{Path: "pd", Props: "modified", Item: "normal"}, {Path: "pd/child.txt", Item: "modified"},
		{Path: "cp", Item: "added", MovedFrom: "src"}, {Path: "src", Item: "deleted", MovedTo: "cp"},
		{Path: "cp/m.txt", Item: "modified"},
	}
	staged := []vcs.FileChange{{Path: "n1/n2/f.txt"}, {Path: "del"}, {Path: "new.txt", OldPath: "old.txt", Kind: vcs.Renamed},
		{Path: "pd"}, {Path: "cp/m.txt"}}
	got, err := commitTargets(staged, entries)
	if err != nil {
		t.Fatal(err)
	}
	// pd/child.txt is not selected: not a target. cp/m.txt needs its added
	// (moved) parent cp, and cp needs its move source src.
	want := []string{"cp", "cp/m.txt", "del", "n1", "n1/n2", "n1/n2/f.txt", "new.txt", "old.txt", "pd", "src"}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	// A deleted directory with its own unselected deletion rows is refused.
	entries = append(entries, statusEntry{Path: "del/c.txt", Item: "deleted"}, statusEntry{Path: "del/d.txt", Item: "deleted"})
	_, err = commitTargets(staged, entries)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != "svn_commit_needs_children" || ae.Params["path"] != "del" ||
		!reflect.DeepEqual(ae.Params["children"], []string{"del/c.txt", "del/d.txt"}) || ae.Params["count"] != 2 {
		t.Fatalf("needs children: %#v", err)
	}
	// ...but accepted when they are selected too.
	staged = append(staged, vcs.FileChange{Path: "del/c.txt"}, vcs.FileChange{Path: "del/d.txt"})
	if _, err := commitTargets(staged, entries); err != nil {
		t.Fatal(err)
	}
}

func TestScopeError(t *testing.T) {
	root := filepath.FromSlash("/wc")
	if runtime.GOOS == "windows" {
		root = `C:\wc`
	}
	ce := &execx.CmdError{Args: []string{"commit"}, ExitCode: 1, Stderr: "svn: E200009: Commit failed (details follow):\nsvn: E200009: '" +
		filepath.Join(root, "m4") + "' is not known to exist in the repository and is not part of the commit, yet its child '" +
		filepath.Join(root, "m4", "y.txt") + "' is part of the commit\n"}
	err := scopeError(ce, root, []string{"m4/y.txt"}, []statusEntry{{Path: "m4", Item: "added"}, {Path: "m4/y.txt", Item: "modified"}})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != "svn_commit_needs_children" || ae.Params["path"] != "m4" {
		t.Fatalf("%#v", err)
	}
	if other := errors.New("x"); scopeError(other, root, nil, nil) != other {
		t.Fatal("unrelated error changed")
	}
}

func TestEscapePath(t *testing.T) {
	if got := escapePath("/thư mục/a@b.txt"); got != "/th%C6%B0%20m%E1%BB%A5c/a%40b.txt" {
		t.Fatal(got)
	}
}

func TestSVNLocaleKeepsEnglishMessagesAndUTF8Paths(t *testing.T) {
	for goos, ctype := range map[string]string{"darwin": "LC_CTYPE=en_US.UTF-8", "linux": "LC_CTYPE=C.UTF-8"} {
		unset, env := svnLocale(goos)
		if !reflect.DeepEqual(unset, []string{"LC_ALL"}) || !slices.Contains(env, ctype) || !slices.Contains(env, "LC_MESSAGES=C") || slices.Contains(env, "LC_ALL=C") {
			t.Errorf("%s: unset=%v env=%v", goos, unset, env)
		}
	}
	if unset, env := svnLocale("windows"); unset != nil || !slices.Contains(env, "LC_ALL=C") {
		t.Errorf("windows: unset=%v env=%v", unset, env)
	}
}
