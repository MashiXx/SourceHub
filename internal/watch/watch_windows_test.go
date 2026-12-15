//go:build windows

package watch

import (
	"encoding/binary"
	"path/filepath"
	"testing"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

func notifyRecord(action uint32, name string, last bool) []byte {
	u := utf16.Encode([]rune(name))
	size := 12 + 2*len(u)
	size = (size + 3) &^ 3 // records are DWORD-aligned
	b := make([]byte, size)
	if !last {
		binary.LittleEndian.PutUint32(b[0:], uint32(size))
	}
	binary.LittleEndian.PutUint32(b[4:], action)
	binary.LittleEndian.PutUint32(b[8:], uint32(2*len(u)))
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[12+2*i:], c)
	}
	return b
}

func TestParseNotify(t *testing.T) {
	dir := `C:\repo`
	buf := append(notifyRecord(windows.FILE_ACTION_ADDED, `src\tệp.go`, false),
		notifyRecord(windows.FILE_ACTION_MODIFIED, `a`, true)...)
	evs := parseNotify(buf, dir)
	if len(evs) != 2 {
		t.Fatalf("got %d events: %+v", len(evs), evs)
	}
	if evs[0].path != filepath.Join(dir, `src\tệp.go`) || evs[0].write {
		t.Fatalf("ev0 = %+v", evs[0])
	}
	if evs[1].path != filepath.Join(dir, "a") || !evs[1].write {
		t.Fatalf("ev1 = %+v", evs[1])
	}
}
