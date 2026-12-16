package svn

import (
	"bytes"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

func TestSVNList(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "a.txt", "alpha\n")
	writeFile(t, f.wc, "sub/b.txt", "bee\n")
	writeFile(t, f.wc, "we@ird.txt", "at\n")
	writeFile(t, f.wc, "dir@x/in.txt", "x\n")
	writeFile(t, f.wc, "with space.txt", "sp\n")
	commitAll(t, f.wc, "first")
	writeFile(t, f.wc, "late.txt", "late\n")
	commitAll(t, f.wc, "second")
	sv(t, f.wc, "lock", "a.txt", "-m", "mine")

	es, err := f.repo.List(bg, f.url+"/trunk", "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	by := map[string]vcs.RemoteEntry{}
	for _, e := range es {
		names = append(names, e.Name)
		by[e.Name] = e
	}
	// Folders first, then files, case-insensitive by name.
	want := "dir@x,sub,a.txt,late.txt,we@ird.txt,with space.txt"
	if got := strings.Join(names, ","); got != want {
		t.Fatalf("order = %s, want %s", got, want)
	}
	a := by["a.txt"]
	if a.Kind != "file" || a.Size != 6 || a.Rev != "2" || a.Author == "" || a.Time == 0 || a.Lock == "" {
		t.Errorf("a.txt = %+v", a)
	}
	if by["sub"].Kind != "dir" || by["sub"].Size != 0 {
		t.Errorf("sub = %+v", by["sub"])
	}
	if !strings.HasSuffix(by["with space.txt"].URL, "/trunk/with%20space.txt") || !strings.HasSuffix(by["we@ird.txt"].URL, "/trunk/we%40ird.txt") {
		t.Errorf("urls: %q %q", by["with space.txt"].URL, by["we@ird.txt"].URL)
	}
	// The returned URL of a folder whose name holds "@" lists fine, and so does a file's parent.
	in, err := f.repo.List(bg, by["dir@x"].URL, "")
	if err != nil || len(in) != 1 || in[0].Name != "in.txt" {
		t.Fatalf("List(dir@x) = %+v, %v", in, err)
	}
	// An older revision does not have the later file.
	old, err := f.repo.List(bg, f.url+"/trunk", "2")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range old {
		if e.Name == "late.txt" {
			t.Error("late.txt listed at r2")
		}
	}
	// "^/" paths resolve against the repository root.
	if es2, err := f.repo.List(bg, "^/trunk", "HEAD"); err != nil || len(es2) != len(es) {
		t.Errorf("List(^/trunk) = %d entries, %v", len(es2), err)
	}
}

func TestSVNListRejectsBadInput(t *testing.T) {
	f := newFixture(t)
	for _, rev := range []string{"-1", "1;2", "r5", "HEAD~1", "1 2", "--x"} {
		if _, err := f.repo.List(bg, f.url+"/trunk", rev); apperr.Code(err) != "svn_invalid_revision" {
			t.Errorf("rev %q: err = %v", rev, err)
		}
	}
	for _, u := range []string{"--help", "-r1", "trunk", "", "file:///x\nfoo"} {
		if _, err := f.repo.List(bg, u, ""); apperr.Code(err) != "svn_invalid_url" {
			t.Errorf("url %q: err = %v", u, err)
		}
	}
}

func TestSVNCat(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "a.txt", "one\n")
	writeFile(t, f.wc, "bin.dat", "ab\x00cd")
	writeFile(t, f.wc, "latin.txt", "caf\xe9\n")
	writeFile(t, f.wc, "pic.png", "\x89PNG\r\n\x1a\nxxxx")
	writeFile(t, f.wc, "dir/x.txt", "x\n")
	writeFile(t, f.wc, "at@.txt", "at\n")
	big := bytes.Repeat([]byte("x"), maxDiffBytes+1)
	writeFile(t, f.wc, "big.txt", string(big))
	commitAll(t, f.wc, "first")
	writeFile(t, f.wc, "a.txt", "two\n")
	sv(t, f.wc, "commit", "-m", "second")

	d, err := f.repo.Cat(bg, f.url+"/trunk/a.txt", "")
	if err != nil || d.New != "two\n" || d.Old != "" || d.Binary || d.TooLarge || d.Path != "a.txt" {
		t.Fatalf("Cat HEAD = %+v, %v", d, err)
	}
	if d, err = f.repo.Cat(bg, f.url+"/trunk/a.txt", "2"); err != nil || d.New != "one\n" {
		t.Errorf("Cat r2 = %+v, %v", d, err)
	}
	if d, err = f.repo.Cat(bg, f.url+"/trunk/bin.dat", ""); err != nil || !d.Binary || d.New != "" {
		t.Errorf("binary = %+v, %v", d, err)
	}
	if d, err = f.repo.Cat(bg, f.url+"/trunk/big.txt", ""); err != nil || !d.TooLarge || d.New != "" {
		t.Errorf("too large = %d bytes, %v (TooLarge %v)", len(d.New), err, d.TooLarge)
	}
	if d, err = f.repo.Cat(bg, f.url+"/trunk/latin.txt", ""); err != nil || !d.NotUTF8 || d.Binary {
		t.Errorf("latin1 = %+v, %v", d, err)
	}
	if d, err = f.repo.Cat(bg, f.url+"/trunk/pic.png", ""); err != nil || !strings.HasPrefix(d.NewImage, "data:image/png;base64,") || d.OldImage != "" || !d.Binary {
		t.Errorf("image = %+v, %v", d, err)
	}
	if d, err = f.repo.Cat(bg, f.url+"/trunk/at%40.txt", ""); err != nil || d.New != "at\n" {
		t.Errorf("at@ = %+v, %v", d, err)
	}
	if _, err = f.repo.Cat(bg, f.url+"/trunk/dir", ""); apperr.Code(err) != "svn_not_file" {
		t.Errorf("folder: %v", err)
	}
	writeFile(t, f.wc, "same/same", "inner\n")
	commitAll(t, f.wc, "add nested folder")
	if _, err = f.repo.Cat(bg, f.url+"/trunk/same", ""); apperr.Code(err) != "svn_not_file" {
		t.Errorf("folder with a same-named child: %v", err)
	}
	if d, err = f.repo.Cat(bg, f.url+"/trunk/same/same", ""); err != nil || d.New != "inner\n" {
		t.Errorf("inner file = %+v, %v", d, err)
	}
	if _, err = f.repo.Cat(bg, f.url+"/trunk/nope.txt", ""); apperr.Code(err) != "svn_path_not_found" {
		t.Errorf("missing: %v", err)
	}
	if _, err = f.repo.Cat(bg, f.url+"/trunk/a.txt", "9999"); err == nil {
		t.Error("future revision should fail")
	}
	if _, err = f.repo.Cat(bg, f.url+"/trunk/a.txt", "x"); apperr.Code(err) != "svn_invalid_revision" {
		t.Errorf("bad rev: %v", err)
	}
}
