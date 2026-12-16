package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"sourcehub/internal/vcs"
)

// TestSVNEndToEnd drives a real svn working copy through the bound API:
// checkout, status, mark for commit, commit, log. Skipped without svn.
func TestSVNEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("svnadmin"); err != nil {
		t.Skip("svnadmin not on PATH")
	}
	base := t.TempDir()
	repoDir := filepath.Join(base, "repo")
	if out, err := exec.Command("svnadmin", "create", repoDir).CombinedOutput(); err != nil {
		t.Fatalf("svnadmin: %v %s", err, out)
	}
	url := "file:///" + strings.TrimPrefix(filepath.ToSlash(repoDir), "/")

	a := NewApp(filepath.Join(base, "settings.json"), nil)
	a.watch = nil
	defer a.shutdown(nil)
	if si := a.SVNInfo(); !si.OK {
		t.Skipf("svn unusable: %s", si.Error)
	}
	wc := filepath.Join(base, "wc")
	info, err := a.Checkout(url, wc, "", "")
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	if info.Kind != vcs.KindSVN || !info.Capabilities.VirtualStaging || info.Capabilities.Push || info.Capabilities.LineStaging {
		t.Fatalf("info = %+v", info)
	}
	if err := os.WriteFile(filepath.Join(wc, "tệp.txt"), []byte("xin chào\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := a.Status(info.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Unstaged) != 1 || st.Unstaged[0].Path != "tệp.txt" {
		t.Fatalf("unstaged = %+v", st.Unstaged)
	}
	if err := a.Stage(info.ID, []string{"tệp.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := a.Commit(info.ID, "thêm tệp", false); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if err := a.Commit(info.ID, "again", true); err == nil {
		t.Fatal("amend on svn should fail")
	}
	log, err := a.Log(info.ID, vcs.LogQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 1 || log[0].Subject != "thêm tệp" {
		t.Fatalf("log = %+v", log)
	}
	st, _ = a.Status(info.ID)
	if len(st.Staged)+len(st.Unstaged) != 0 {
		t.Fatalf("status after commit = %+v", st)
	}
	if err := a.Cleanup(info.ID); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
}
