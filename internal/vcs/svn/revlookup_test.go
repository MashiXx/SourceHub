package svn

import (
	"testing"

	"sourcehub/internal/apperr"
	"sourcehub/internal/vcs"
)

func TestRevisionSearchExact(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "a.txt", "1")
	commitAll(t, f.wc, "trunk one") // r2
	// A branch (outside the WC URL) with its own commit.
	sv(t, "", "copy", "-m", "branch", f.url+"/trunk", f.url+"/branches/b") // r3
	bwc := f.dir + "/bwc"
	sv(t, "", "checkout", f.url+"/branches/b", bwc)
	writeFile(t, bwc, "b.txt", "b")
	commitAll(t, bwc, "branch only") // r4
	writeFile(t, f.wc, "a.txt", "2")
	commitAll(t, f.wc, "trunk two") // r5
	r := f.repo

	// In history: exactly that revision, no older one.
	got, err := r.Log(bg, vcs.LogQuery{Search: "r5", SearchKind: "hash"})
	if err != nil || len(got) != 1 || got[0].Hash != "5" {
		t.Fatalf("r5: %v %v", got, err)
	}
	// Second page of a revision lookup is empty (no repeat).
	if got, err = r.Log(bg, vcs.LogQuery{Search: "5", SearchKind: "hash", Skip: 1, Limit: 1}); err != nil || len(got) != 0 {
		t.Fatalf("second page: %v %v", got, err)
	}
	// r4 touched only the branch: not in this history (no fallback to an older revision).
	if _, err = r.Log(bg, vcs.LogQuery{Search: "4", SearchKind: "hash"}); apperr.Code(err) != "svn_rev_not_in_history" {
		t.Fatalf("r4: %v", err)
	}
	// Revision beyond HEAD.
	if _, err = r.Log(bg, vcs.LogQuery{Search: "99", SearchKind: "hash"}); apperr.Code(err) != "svn_rev_not_in_history" {
		t.Fatalf("r99: %v", err)
	}
	// Not a number is an input error, not "not in history".
	if _, err = r.Log(bg, vcs.LogQuery{Search: "abc", SearchKind: "hash"}); apperr.Code(err) != "svn_invalid_revision" {
		t.Fatalf("abc: %v", err)
	}
}

func TestRevisionInfoOutsideWorkingCopyURL(t *testing.T) {
	f := newFixture(t)
	sv(t, "", "copy", "-m", "branch", f.url+"/trunk", f.url+"/branches/b") // r2
	bwc := f.dir + "/bwc"
	sv(t, "", "checkout", f.url+"/branches/b", bwc)
	writeFile(t, bwc, "b.txt", "b")
	commitAll(t, bwc, "branch only") // r3
	ri, err := f.repo.RevisionInfo(bg, "^/branches/b", "3")
	if err != nil {
		t.Fatal(err)
	}
	if ri.Commit.Hash != "3" || ri.Commit.Subject != "branch only" || ri.Selection != "/branches/b" {
		t.Fatalf("info = %+v", ri)
	}
	if len(ri.Paths) != 1 || ri.Paths[0].Path != "/branches/b/b.txt" || ri.Paths[0].Action != "A" || !ri.Paths[0].InSelection {
		t.Fatalf("paths = %+v", ri.Paths)
	}
	// Selecting the trunk flags the branch path as outside the selection.
	if ri, _ = f.repo.RevisionInfo(bg, "^/trunk", "3"); ri.Paths[0].InSelection {
		t.Fatal("branch path must not be flagged for /trunk")
	}
	if _, err = f.repo.RevisionInfo(bg, "^/trunk", "99"); apperr.Code(err) != "svn_revision_not_found" {
		t.Fatalf("missing: %v", err)
	}
}

func TestLogSearchFieldFilters(t *testing.T) {
	f := newFixture(t)
	// author is the OS/svn user; use messages that mention it and a message-only word.
	for i, m := range []string{"alpha change", "beta change"} {
		writeFile(t, f.wc, "f.txt", string(rune('a'+i)))
		commitAll(t, f.wc, m)
	}
	all, err := f.repo.Log(bg, vcs.LogQuery{Limit: 5})
	if err != nil || len(all) < 2 || all[0].Author == "" {
		t.Fatalf("log: %v %v", all, err)
	}
	author := all[0].Author
	// A message that contains the author's name but is not authored "by" a matching name.
	writeFile(t, f.wc, "f.txt", "z")
	commitAll(t, f.wc, "thanks "+author+" for the idea")
	// message-only: matches the message mentioning the author name.
	got, err := f.repo.Log(bg, vcs.LogQuery{Search: "thanks", SearchKind: "message"})
	if err != nil || len(got) != 1 {
		t.Fatalf("message: %v %v", got, err)
	}
	// author-only for a word that is only in a message must find nothing.
	if got, err = f.repo.Log(bg, vcs.LogQuery{Search: "alpha", SearchKind: "author"}); err != nil || len(got) != 0 {
		t.Fatalf("author(alpha): %v %v", got, err)
	}
	// message-only for the author's name finds only the message that mentions it.
	if got, err = f.repo.Log(bg, vcs.LogQuery{Search: author, SearchKind: "message"}); err != nil || len(got) != 1 || got[0].Subject != "thanks "+author+" for the idea" {
		t.Fatalf("message(author): %v %v", got, err)
	}
	// author-only for the author's name: every commit (all authored by them), incl. paging.
	got, err = f.repo.Log(bg, vcs.LogQuery{Search: author, SearchKind: "author", Limit: 2})
	if err != nil || len(got) != 2 {
		t.Fatalf("author page 1: %v %v", got, err)
	}
	p2, err := f.repo.Log(bg, vcs.LogQuery{Search: author, SearchKind: "author", Limit: 2, Skip: 2})
	if err != nil || len(p2) == 0 || p2[0].Hash == got[0].Hash || p2[0].Hash == got[1].Hash {
		t.Fatalf("author page 2: %v %v", p2, err)
	}
}

func TestRevisionInfoSelectionBoundaries(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.wc, "a.txt", "1")
	commitAll(t, f.wc, "one") // r2
	// URL under a sibling prefix of the repository root: no selection at all.
	ri, err := f.repo.RevisionInfo(bg, f.url+"2/trunk", "2")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ri.Paths {
		if p.InSelection {
			t.Fatalf("path %s must not be in the selection of a foreign URL", p.Path)
		}
	}
	// A folder whose name is a prefix of a sibling ("/trunk" vs "/trunk2") must not match it.
	ri, _ = f.repo.RevisionInfo(bg, "^/trun", "2")
	for _, p := range ri.Paths {
		if p.InSelection {
			t.Fatalf("path %s matched the /trun prefix", p.Path)
		}
	}
	if ri, _ = f.repo.RevisionInfo(bg, "^/trunk", "2"); !ri.Paths[0].InSelection {
		t.Fatal("trunk path must be selected")
	}
}
