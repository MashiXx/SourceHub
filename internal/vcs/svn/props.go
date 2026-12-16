package svn

import (
	"context"
	"encoding/base64"
	"encoding/xml"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"sourcehub/internal/apperr"
)

// propNameRE is svn's property-name syntax; it also keeps a name from being
// read as an option (no leading "-").
var propNameRE = regexp.MustCompile(`^[A-Za-z_:][A-Za-z0-9_:.\-]*$`)

func checkPropName(name string) error {
	if !propNameRE.MatchString(name) {
		return apperr.New(ErrInvalidProperty.Code, "name", name)
	}
	return nil
}

// propTarget returns the command-line target for a property operation: ""/"."
// is the working copy root (which `insideRoot` refuses for other operations).
func (r *Repo) propTarget(rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" || rel == "." {
		return "./.@", nil
	}
	_, key, err := r.insideRoot(rel)
	if err != nil {
		return "", err
	}
	return localArg(key), nil
}

type xProps struct {
	Targets []struct {
		Props []struct {
			Name     string `xml:"name,attr"`
			Encoding string `xml:"encoding,attr"`
			Value    string `xml:",chardata"`
		} `xml:"property"`
	} `xml:"target"`
}

// Properties returns all versioned properties of path.
func (r *Repo) Properties(ctx context.Context, p string) (map[string]string, error) {
	m, _, err := r.PropertiesEx(ctx, p)
	return m, err
}

// PropertiesEx returns the properties and the names of those whose value is
// not valid UTF-8 (read-only for the UI).
func (r *Repo) PropertiesEx(ctx context.Context, p string) (map[string]string, []string, error) {
	tgt, err := r.propTarget(p)
	if err != nil {
		return nil, nil, err
	}
	out, err := r.run(ctx, false, "proplist", "--verbose", "--xml", tgt)
	if err != nil {
		return nil, nil, err
	}
	var x xProps
	if err := xml.Unmarshal(out, &x); err != nil {
		return nil, nil, xmlErr("proplist", err)
	}
	res := map[string]string{}
	ro := []string{}
	for _, t := range x.Targets {
		for _, pr := range t.Props {
			// encoding/xml already normalizes CR/CRLF to LF, so a property value
			// holding a CR loses it when read (and when edited and saved).
			v := decodePropValue(pr.Encoding, pr.Value)
			if !utf8.ValidString(v) {
				ro = append(ro, pr.Name)
			}
			res[pr.Name] = strings.ToValidUTF8(v, "\uFFFD")
		}
	}
	return res, ro, nil
}

// decodePropValue decodes the base64 form svn uses for values that are not
// XML-safe (control characters, invalid UTF-8). Undecodable text is returned as is.
func decodePropValue(enc, v string) string {
	if enc != "base64" {
		// svn on Windows prints line ends as &#13;&#10; (kept by encoding/xml);
		// svn:* values are stored with LF. A user property holding CR loses it
		// when edited and saved.
		return strings.ReplaceAll(v, "\r\n", "\n")
	}
	b, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(v), ""))
	if err != nil {
		return v
	}
	return string(b)
}

// SetProperty sets name to value. The value goes through a temporary file
// (-F), never the command line, so a value starting with "-" or holding
// newlines (svn:ignore, svn:externals) is safe.
func (r *Repo) SetProperty(ctx context.Context, p, name, value string) error {
	if err := checkPropName(name); err != nil {
		return err
	}
	tgt, err := r.propTarget(p)
	if err != nil {
		return err
	}
	return r.write(ctx, func() error { return r.setProp(ctx, tgt, name, value) })
}

func (r *Repo) setProp(ctx context.Context, tgt, name, value string) error {
	f, cleanup, err := writeTemp("sourcehub-svn-prop-*.txt", []byte(value))
	if err != nil {
		return err
	}
	defer cleanup()
	_, err = r.run(ctx, false, "propset", name, "-F", f, tgt)
	return err
}

// DeleteProperty removes the property from path.
func (r *Repo) DeleteProperty(ctx context.Context, p, name string) error {
	if err := checkPropName(name); err != nil {
		return err
	}
	tgt, err := r.propTarget(p)
	if err != nil {
		return err
	}
	return r.write(ctx, func() error {
		_, err := r.run(ctx, false, "propdel", name, tgt)
		return err
	})
}

// Ignore adds each path's name to the svn:ignore property of its parent
// folder (existing lines are kept, duplicates not added). For a path inside an
// unversioned folder the top-most unversioned folder is ignored instead,
// since only versioned folders carry properties.
func (r *Repo) Ignore(ctx context.Context, paths []string) error {
	keys, err := r.keys(paths)
	if err != nil || len(keys) == 0 {
		return err
	}
	for _, k := range keys {
		if strings.ContainsAny(k, "\r\n") {
			return pathErr(ErrInvalidPath, k)
		}
	}
	return r.write(ctx, func() error {
		byDir := map[string][]string{}
		for _, k := range keys {
			top := k
			for d := path.Dir(k); d != "." && d != "/"; d = path.Dir(d) {
				if _, err := r.run(ctx, false, "info", "--xml", localArg(d)); err == nil {
					break
				}
				top = d
			}
			dir := path.Dir(top)
			byDir[dir] = append(byDir[dir], path.Base(top))
		}
		dirs := make([]string, 0, len(byDir))
		for d := range byDir {
			dirs = append(dirs, d)
		}
		sort.Strings(dirs)
		for _, d := range dirs {
			tgt, err := r.propTarget(d)
			if err != nil {
				return err
			}
			props, err := r.Properties(ctx, d)
			if err != nil {
				return err
			}
			cur := props["svn:ignore"]
			have := map[string]bool{}
			for _, l := range strings.Split(strings.ReplaceAll(cur, "\r", ""), "\n") {
				have[l] = true
			}
			add := ""
			for _, name := range byDir[d] {
				pat := globEscape(name)
				if !have[pat] {
					have[pat] = true
					add += pat + "\n"
				}
			}
			if add == "" {
				continue
			}
			if cur != "" && !strings.HasSuffix(cur, "\n") {
				cur += "\n"
			}
			if err := r.setProp(ctx, tgt, "svn:ignore", cur+add); err != nil {
				return err
			}
		}
		return nil
	})
}

// globEscape escapes the glob characters svn:ignore patterns understand.
func globEscape(name string) string {
	var b strings.Builder
	for _, c := range name {
		if strings.ContainsRune(`*?[]\`, c) {
			b.WriteByte('\\')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// ChangelistAdd puts files into the named changelist (`svn changelist`).
func (r *Repo) ChangelistAdd(ctx context.Context, name string, paths []string) error {
	name = strings.TrimSpace(name)
	if name == "" || strings.HasPrefix(name, "-") || strings.ContainsAny(name, "\r\n") {
		return apperr.New(ErrInvalidChangelist.Code, "name", name)
	}
	keys, err := r.keys(paths)
	if err != nil || len(keys) == 0 {
		return err
	}
	return r.write(ctx, func() error { return r.withTargets(ctx, keys, "changelist", name) })
}

// ChangelistRemove takes files out of their changelist.
func (r *Repo) ChangelistRemove(ctx context.Context, paths []string) error {
	keys, err := r.keys(paths)
	if err != nil || len(keys) == 0 {
		return err
	}
	return r.write(ctx, func() error { return r.withTargets(ctx, keys, "changelist", "--remove") })
}
