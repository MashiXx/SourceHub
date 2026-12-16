package svn

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

func wantErrCode(t *testing.T, err error, code string) {
	t.Helper()
	if apperr.Code(err) != code {
		t.Fatalf("want code %s, got %v", code, err)
	}
}

func sha(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// textConflict commits "a\nTHEIRS\nc\n" from another working copy while f.wc
// edits the same line, then runs `svn update` in f.wc (a text conflict).
// g.txt gets a tree conflict (deleted upstream, edited locally).
func textConflict(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	writeFile(t, f.wc, "f.txt", "a\nb\nc\n")
	writeFile(t, f.wc, "g.txt", "g\n")
	commitAll(t, f.wc, "add")
	other := f.checkout(t, "other")
	writeFile(t, other, "f.txt", "a\nTHEIRS\nc\n")
	sv(t, other, "rm", "g.txt")
	sv(t, other, "commit", "-m", "theirs")
	writeFile(t, f.wc, "f.txt", "a\nMINE\nc\n")
	writeFile(t, f.wc, "g.txt", "mine\n")
	sv(t, f.wc, "update", "--accept", "postpone")
	return f
}

func TestSVNConflicts3Capability(t *testing.T) {
	f := newFixture(t)
	if !f.repo.Capabilities().Conflicts3 {
		t.Fatal("svn must report Conflicts3")
	}
	var _ vcs.ConflictResolver = f.repo
}

func TestSVNConflictSides(t *testing.T) {
	f := textConflict(t)
	s, err := f.repo.ConflictSides(bg, "f.txt")
	if err != nil {
		t.Fatal(err)
	}
	working := readFile(t, f.wc, "f.txt")
	if s.Base != "a\nb\nc\n" || s.Ours != "a\nMINE\nc\n" || s.Theirs != "a\nTHEIRS\nc\n" || s.Working != working {
		t.Fatalf("sides %+v", s)
	}
	if !strings.Contains(working, "<<<<<<<") {
		t.Fatalf("no markers in %q", working)
	}
	if !s.HasBase || !s.HasOurs || !s.HasTheirs || !s.HasWorking || s.Binary || s.WorkingHash != sha(working) {
		t.Fatalf("flags %+v", s)
	}
	if s.Operation != "update" || s.OursLabel != "r2" || s.TheirsLabel != "r3" {
		t.Fatalf("labels op=%q ours=%q theirs=%q", s.Operation, s.OursLabel, s.TheirsLabel)
	}
	_, err = f.repo.ConflictSides(bg, "g.txt")
	wantErrCode(t, err, "tree_conflict")
	writeFile(t, f.wc, "clean.txt", "x")
	_, err = f.repo.ConflictSides(bg, "clean.txt")
	wantErrCode(t, err, "not_conflicted")
}

func TestSVNResolveContent(t *testing.T) {
	f := textConflict(t)
	s, err := f.repo.ConflictSides(bg, "f.txt")
	if err != nil {
		t.Fatal(err)
	}
	// Stale: refused, nothing written, still conflicted.
	wantErrCode(t, f.repo.ResolveContent(bg, "f.txt", "other\n", "x\n"), "conflict_file_changed")
	if readFile(t, f.wc, "f.txt") != s.Working {
		t.Fatal("file overwritten")
	}
	if err := f.repo.ResolveContent(bg, "f.txt", s.Working, "a\nMINE\nTHEIRS\nc\n"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, f.wc, "f.txt"); got != "a\nMINE\nTHEIRS\nc\n" {
		t.Fatalf("working %q", got)
	}
	for _, aux := range []string{"f.txt.mine", "f.txt.r2", "f.txt.r3"} {
		if exists(f.wc, aux) {
			t.Fatalf("%s left after resolve", aux)
		}
	}
	st, err := f.repo.Status(bg)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range st.Unstaged {
		if c.Path == "f.txt" && c.Kind != vcs.Modified {
			t.Fatalf("f.txt still %s", c.Kind)
		}
	}
	wantErrCode(t, f.repo.ResolveContent(bg, "f.txt", "a\nMINE\nTHEIRS\nc\n", "y"), "not_conflicted")
}

func TestSVNResolveSide(t *testing.T) {
	f := textConflict(t)
	s, _ := f.repo.ConflictSides(bg, "f.txt")
	wantErrCode(t, f.repo.ResolveSide(bg, "f.txt", "theirs", sha("stale")), "conflict_file_changed")
	wantErrCode(t, f.repo.ResolveSide(bg, "f.txt", "both", s.WorkingHash), "invalid_side")
	if err := f.repo.ResolveSide(bg, "f.txt", "theirs", s.WorkingHash); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, f.wc, "f.txt"); got != "a\nTHEIRS\nc\n" {
		t.Fatalf("working %q", got)
	}
	// Tree conflict: svn 1.14 refuses theirs-full ("inapplicable"); a coded
	// error, nothing changed. Ours keeps the local state (--accept working).
	wantErrCode(t, f.repo.ResolveSide(bg, "g.txt", "theirs", ""), "resolve_option_inapplicable")
	if err := f.repo.ResolveSide(bg, "g.txt", "ours", ""); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, f.wc, "g.txt"); got != "mine\n" {
		t.Fatalf("g.txt %q", got)
	}
	st, _ := f.repo.Status(bg)
	for _, c := range st.Unstaged {
		if c.Kind == vcs.Conflicted {
			t.Fatalf("still conflicted: %+v", c)
		}
	}
}

func TestSVNResolveContentRefusesLinkParent(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "d/f.txt", "a\n")
	commitAll(t, f.wc, "add")
	other := f.checkout(t, "other")
	writeFile(t, other, "d/f.txt", "theirs\n")
	sv(t, other, "commit", "-m", "theirs")
	writeFile(t, f.wc, "d/f.txt", "mine\n")
	sv(t, f.wc, "update", "--accept", "postpone")
	s, err := f.repo.ConflictSides(bg, "d/f.txt")
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	writeFile(t, outside, "f.txt", s.Working)
	if err := os.Rename(filepath.Join(f.wc, "d"), filepath.Join(f.dir, "d-real")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(f.wc, "d")); err != nil {
		t.Skipf("symlink: %v", err)
	}
	wantErrCode(t, f.repo.ResolveContent(bg, "d/f.txt", s.Working, "pwned\n"), "conflict_link")
	if got := readFile(t, outside, "f.txt"); got != s.Working {
		t.Fatalf("outside file changed: %q", got)
	}
}

// A file with a text AND a property conflict: `svn resolve --accept working` would also mark
// the property conflict resolved and drop the incoming property change (.prej deleted), so
// the merge editor refuses both resolve paths and points to the terminal.
func TestSVNTextAndPropertyConflictRefused(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "f.txt", "a\nb\nc\n")
	commitAll(t, f.wc, "add")
	other := f.checkout(t, "other")
	writeFile(t, other, "f.txt", "a\nTHEIRS\nc\n")
	sv(t, other, "propset", "color", "red", "f.txt")
	sv(t, other, "commit", "-m", "theirs")
	writeFile(t, f.wc, "f.txt", "a\nMINE\nc\n")
	sv(t, f.wc, "propset", "color", "blue", "f.txt")
	sv(t, f.wc, "update", "--accept", "postpone")
	if !exists(f.wc, "f.txt.prej") {
		t.Fatal("fixture: no property conflict")
	}
	_, err := f.repo.ConflictSides(bg, "f.txt")
	wantErrCode(t, err, "property_conflict")
	working := readFile(t, f.wc, "f.txt")
	wantErrCode(t, f.repo.ResolveContent(bg, "f.txt", working, "a\nMINE\nc\n"), "property_conflict")
	wantErrCode(t, f.repo.ResolveSide(bg, "f.txt", "ours", sha(working)), "property_conflict")
	if readFile(t, f.wc, "f.txt") != working || !exists(f.wc, "f.txt.prej") {
		t.Fatal("nothing may change")
	}
}
