package svn

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"sourcehub/internal/apperr"
)

// Minimum supported svn version (1.8: wc format, --xml details, moved-from/to).
const minMajor, minMinor = 1, 8

// Replaceable in tests.
var (
	lookPath   = exec.LookPath
	statFile   = os.Stat
	getenv     = os.Getenv
	executable = os.Executable
)

// versionOf is replaceable in tests; it goes through execx.Runner so no
// console window flashes.
var versionOf = func(path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := NewRunner(path).Run(ctx, "", "--version", "--quiet")
	return string(out), err
}

// knownVersions caches `svn --version --quiet` per binary path (filled by
// FindSVN, or lazily by stdinPasswordOK).
var knownVersions sync.Map

// macSVNDirs: Homebrew (Apple silicon, Intel) and MacPorts install folders.
var macSVNDirs = []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"}

// svnCandidates lists where svn is looked for, in order: PATH, then the
// usual Windows install folders (TortoiseSVN with command line tools,
// SlikSVN, CollabNet/plain Subversion) under %ProgramFiles% and
// %ProgramFiles(x86)%, then a portable svn bundled next to the app
// (<exe dir>\svn\bin\svn.exe).
func svnCandidates() []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if p == "" {
			return
		}
		k := strings.ToLower(filepath.Clean(p))
		if !seen[k] {
			seen[k] = true
			out = append(out, p)
		}
	}
	if p, err := lookPath("svn"); err == nil {
		add(p)
	}
	exe := "svn"
	if runtime.GOOS == "windows" {
		exe = "svn.exe"
	}
	if runtime.GOOS == "darwin" {
		// A Finder-launched app gets a minimal PATH (/usr/bin:/bin:...), without Homebrew/MacPorts.
		for _, dir := range macSVNDirs {
			p := filepath.Join(dir, exe)
			if fi, err := statFile(p); err == nil && fi.Mode().IsRegular() {
				add(p)
			}
		}
	}
	for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		base := getenv(env)
		if base == "" {
			continue
		}
		for _, sub := range []string{"TortoiseSVN", "SlikSvn", "Subversion"} {
			p := filepath.Join(base, sub, "bin", exe)
			if fi, err := statFile(p); err == nil && fi.Mode().IsRegular() {
				add(p)
			}
		}
	}
	if self, err := executable(); err == nil {
		p := filepath.Join(filepath.Dir(self), "svn", "bin", exe)
		if fi, err := statFile(p); err == nil && fi.Mode().IsRegular() {
			add(p)
		}
	}
	return out
}

// FindSVN locates svn (see svnCandidates) and checks it is ≥ 1.8. The first
// candidate that passes the version check wins; when none does, the first
// candidate's error is returned (ErrSVNNotFound when there is no candidate).
func FindSVN() (path, version string, err error) {
	cands := svnCandidates()
	if len(cands) == 0 {
		return "", "", ErrSVNNotFound
	}
	var firstErr error
	var firstPath, firstVersion string
	for _, c := range cands {
		v, err := checkSVN(c)
		if err == nil {
			return c, v, nil
		}
		if firstErr == nil {
			firstErr, firstPath, firstVersion = err, c, v
		}
	}
	return firstPath, firstVersion, firstErr
}

// checkSVN runs `svn --version --quiet` and checks the minimum version.
func checkSVN(path string) (string, error) {
	out, err := versionOf(path)
	if err != nil {
		return "", apperr.Wrap(ErrSVNNotFound.Code, err)
	}
	version := strings.TrimSpace(out)
	major, minor, ok := parseVersion(version)
	if !ok {
		return version, apperr.New(ErrSVNVersionUnknown.Code, "output", version)
	}
	if major < minMajor || (major == minMajor && minor < minMinor) {
		return version, apperr.New(ErrSVNTooOld.Code, "version", version,
			"required", fmt.Sprintf("%d.%d", minMajor, minMinor))
	}
	knownVersions.Store(path, version)
	return version, nil
}

// StdinPasswordMinMajor/StdinPasswordMinMinor is the first svn version with
// --password-from-stdin (1.10). Older clients (1.8/1.9) get a password only
// as a --password argument, which other local processes can read from the
// process list: the UI should warn before using a password with them.
const (
	StdinPasswordMinMajor = 1
	StdinPasswordMinMinor = 10
)

// StdinPasswordSupported reports whether an svn of version "x.y[.z]" accepts
// --password-from-stdin. Unparsable versions report false.
func StdinPasswordSupported(version string) bool {
	major, minor, ok := parseVersion(strings.TrimSpace(version))
	return ok && (major > StdinPasswordMinMajor || (major == StdinPasswordMinMajor && minor >= StdinPasswordMinMinor))
}

// stdinPasswordOK reports whether the svn at bin supports
// --password-from-stdin (svn ≥ 1.10). Unknown versions report false, so a
// password is then passed with --password (what svn 1.8/1.9 accept).
func stdinPasswordOK(bin string) bool {
	v, ok := knownVersions.Load(bin)
	if !ok {
		out, err := versionOf(bin)
		if err != nil {
			return false
		}
		v = strings.TrimSpace(out)
		knownVersions.Store(bin, v)
	}
	return StdinPasswordSupported(v.(string))
}
