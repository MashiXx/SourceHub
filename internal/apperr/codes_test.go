package apperr

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Codes built dynamically (not as a literal in apperr.New/Wrap).
var dynamicCodes = []string{"canceled", "timeout"}

var codeRe = regexp.MustCompile(`apperr\.(?:New|Wrap)\("([a-z0-9_]+)"`)

// Every code used in internal/ must have vi and en text in the frontend's
// error-messages.ts, or the user would see "err.<code>".
func TestEveryCodeHasMessages(t *testing.T) {
	msgs, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "lib", "i18n", "error-messages.ts"))
	if err != nil {
		t.Skipf("frontend not present: %v", err)
	}
	text := string(msgs)
	enAt := strings.Index(text, "\n  en: {")
	if enAt < 0 {
		t.Fatal("error-messages.ts: en block not found")
	}
	vi, en := text[:enAt], text[enAt:]

	codes := map[string]string{}
	for _, c := range dynamicCodes {
		codes[c] = "dynamic"
	}
	err = filepath.WalkDir("..", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range codeRe.FindAllStringSubmatch(string(b), -1) {
			codes[m[1]] = p
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) < 20 {
		t.Fatalf("found only %d codes; regexp broken?", len(codes))
	}
	for c, where := range codes {
		key := "'err." + c + "'"
		if !strings.Contains(vi, key) {
			t.Errorf("%s (%s): missing vi text", c, where)
		}
		if !strings.Contains(en, key) {
			t.Errorf("%s (%s): missing en text", c, where)
		}
	}
}
