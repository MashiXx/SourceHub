package svn

import (
	"encoding/xml"
	"path"
	"strconv"
	"strings"
	"time"

	"sourcehub/internal/apperr"
)

func xmlErr(what string, err error) error {
	return apperr.Wrap(ErrBadXML.Code, err, "what", what)
}

// ---- svn info --xml ----

type xInfo struct {
	Entries []xInfoEntry `xml:"entry"`
}

type xInfoEntry struct {
	Path        string  `xml:"path,attr"`
	Revision    infoRev `xml:"revision,attr"`
	Kind        string  `xml:"kind,attr"`
	URL         string  `xml:"url"`
	RelativeURL string  `xml:"relative-url"`
	RepoRoot    string  `xml:"repository>root"`
	WCRoot      string  `xml:"wc-info>wcroot-abspath"`
	Checksum    string  `xml:"wc-info>checksum"`
	Schedule    string  `xml:"wc-info>schedule"`
}

// wcInfo is what the Repo needs to know about its working copy root.
type wcInfo struct {
	Revision    int64
	URL         string
	RelativeURL string // e.g. "^/trunk"
	RepoRoot    string
}

// infoRev is `svn info`'s revision attribute. For a node scheduled for
// addition svn writes text there ("Resource is not under version control."),
// which reads as 0.
type infoRev int64

func (r *infoRev) UnmarshalXMLAttr(a xml.Attr) error {
	n, err := strconv.ParseInt(strings.TrimSpace(a.Value), 10, 64)
	if err != nil {
		n = 0
	}
	*r = infoRev(n)
	return nil
}

func parseInfo(out []byte) ([]xInfoEntry, error) {
	var x xInfo
	if err := xml.Unmarshal(out, &x); err != nil {
		return nil, xmlErr("info", err)
	}
	return x.Entries, nil
}

// ---- svn status --xml ----

type xStatus struct {
	Targets []xTarget `xml:"target"`
	// Changelists are siblings of the targets: svn prints the entries that
	// belong to a changelist grouped after all targets.
	Changelists []xChangelist `xml:"changelist"`
}

type xTarget struct {
	Path    string       `xml:"path,attr"`
	Entries []xEntry     `xml:"entry"`
	Against *xRevisionAt `xml:"against"`
}

// xChangelist groups the entries of one changelist (svn prints them after the
// target's ungrouped entries).
type xChangelist struct {
	Name    string   `xml:"name,attr"`
	Entries []xEntry `xml:"entry"`
}

type xLock struct {
	Owner string `xml:"owner"`
}

type xRevisionAt struct {
	Revision int64 `xml:"revision,attr"`
}

type xEntry struct {
	Path  string     `xml:"path,attr"`
	WC    xWCStatus  `xml:"wc-status"`
	Repos *xWCStatus `xml:"repos-status"`
}

type xWCStatus struct {
	Item           string `xml:"item,attr"`
	Props          string `xml:"props,attr"`
	Revision       int64  `xml:"revision,attr"`
	TreeConflicted string `xml:"tree-conflicted,attr"`
	Copied         string `xml:"copied,attr"`
	MovedFrom      string `xml:"moved-from,attr"`
	MovedTo        string `xml:"moved-to,attr"`
	Lock           *xLock `xml:"lock"`
	// Commit: the last change of the item (status -v only).
	Commit *xCommit `xml:"commit"`
}

type xCommit struct {
	Revision int64  `xml:"revision,attr"`
	Author   string `xml:"author"`
}

// statusEntry is one changed path of `svn status`.
type statusEntry struct {
	Path       string // slash-separated, relative to the WC root
	Item       string // svn's item state, e.g. "modified", "missing"
	Props      string
	Conflict   bool   // text, property or tree conflict
	MovedFrom  string // slash-separated, relative to the WC root
	MovedTo    string
	Changelist string
	// LockOwner: owner of the lock this working copy holds (WC lock token);
	// ReposLockOwner: owner of the repository's lock (status -u only).
	LockOwner      string
	ReposLockOwner string
	// ReposChanged: with -u, the item is out of date (repos-status not "none").
	ReposChanged bool
	// Collapsed: why an unversioned directory is listed as one entry instead
	// of its files (set by expandUnversioned; "" when it is not a directory).
	Collapsed collapseReason
}

func parseStatus(out []byte) ([]statusEntry, error) {
	var x xStatus
	if err := xml.Unmarshal(out, &x); err != nil {
		return nil, xmlErr("status", err)
	}
	var res []statusEntry
	type grouped struct {
		e  xEntry
		cl string
	}
	var all []grouped
	for _, t := range x.Targets {
		for _, e := range t.Entries {
			all = append(all, grouped{e, ""})
		}
	}
	for _, c := range x.Changelists {
		for _, e := range c.Entries {
			all = append(all, grouped{e, c.Name})
		}
	}
	{
		for _, g := range all {
			e := g.e
			p := cleanRel(e.Path)
			se := statusEntry{
				Changelist: g.cl,
				Path:       p,
				Item:       e.WC.Item,
				Props:      e.WC.Props,
				Conflict:   e.WC.Item == "conflicted" || e.WC.Props == "conflicted" || e.WC.TreeConflicted == "true",
				MovedFrom:  cleanRel(e.WC.MovedFrom),
				MovedTo:    cleanRel(e.WC.MovedTo),
			}
			if e.WC.Lock != nil {
				se.LockOwner = e.WC.Lock.Owner
			}
			if e.Repos != nil {
				if e.Repos.Lock != nil {
					se.ReposLockOwner = e.Repos.Lock.Owner
				}
				se.ReposChanged = (e.Repos.Item != "" && e.Repos.Item != "none") ||
					(e.Repos.Props != "" && e.Repos.Props != "none")
			}
			res = append(res, se)
		}
	}
	return res, nil
}

// cleanRel turns an svn path (may use backslashes, "." for the root) into the
// slash-separated form used everywhere ("" for the root).
func cleanRel(p string) string {
	if p == "" {
		return ""
	}
	p = strings.ReplaceAll(p, "\\", "/")
	p = path.Clean(p)
	if p == "." {
		return ""
	}
	return strings.TrimPrefix(p, "./")
}

// ---- svn log --xml ----

type xLog struct {
	Entries []xLogEntry `xml:"logentry"`
}

type xLogEntry struct {
	Revision int64      `xml:"revision,attr"`
	Author   string     `xml:"author"`
	Date     string     `xml:"date"`
	Msg      string     `xml:"msg"`
	Paths    []xLogPath `xml:"paths>path"`
}

type xLogPath struct {
	Action       string `xml:"action,attr"`
	Kind         string `xml:"kind,attr"`
	CopyFromPath string `xml:"copyfrom-path,attr"`
	CopyFromRev  int64  `xml:"copyfrom-rev,attr"`
	PropMods     string `xml:"prop-mods,attr"`
	Path         string `xml:",chardata"`
}

func parseLog(out []byte) ([]xLogEntry, error) {
	var x xLog
	if err := xml.Unmarshal(out, &x); err != nil {
		return nil, xmlErr("log", err)
	}
	return x.Entries, nil
}

func parseSVNTime(s string) int64 {
	if s == "" {
		return 0
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return 0
	}
	return t.Unix()
}

// splitMessage returns the first line and the rest (trimmed).
func splitMessage(msg string) (subject, body string) {
	msg = strings.ReplaceAll(msg, "\r\n", "\n")
	subject, body, _ = strings.Cut(msg, "\n")
	return strings.TrimSpace(subject), strings.Trim(body, "\n \t")
}

// ---- svn list --xml ----

type xLists struct {
	Lists []xList `xml:"list"`
}

type xList struct {
	Path    string       `xml:"path,attr"`
	Entries []xListEntry `xml:"entry"`
}

type xListEntry struct {
	Kind   string `xml:"kind,attr"`
	Name   string `xml:"name"`
	Size   string `xml:"size"`
	Commit struct {
		Revision int64  `xml:"revision,attr"`
		Author   string `xml:"author"`
		Date     string `xml:"date"`
	} `xml:"commit"`
	Lock struct {
		Owner string `xml:"owner"`
	} `xml:"lock"`
}

func parseList(out []byte) ([]xListEntry, error) {
	var x xLists
	if err := xml.Unmarshal(out, &x); err != nil {
		return nil, xmlErr("list", err)
	}
	var res []xListEntry
	for _, l := range x.Lists {
		res = append(res, l.Entries...)
	}
	return res, nil
}

func (e xListEntry) size() int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(e.Size), 10, 64)
	return n
}

// ---- version ----

// parseVersion reads "1.14.2" (from `svn --version --quiet`).
func parseVersion(s string) (major, minor int, ok bool) {
	s = strings.TrimSpace(s)
	f := strings.SplitN(s, ".", 3)
	if len(f) < 2 {
		return 0, 0, false
	}
	var err1, err2 error
	major, err1 = strconv.Atoi(f[0])
	minor, err2 = strconv.Atoi(strings.TrimRightFunc(f[1], func(r rune) bool { return r < '0' || r > '9' }))
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return major, minor, true
}
