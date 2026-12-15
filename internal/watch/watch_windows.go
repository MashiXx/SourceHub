//go:build windows

package watch

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const notifyFilter = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME |
	windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE

// startDir watches dir and its whole subtree with a single
// ReadDirectoryChangesW handle. Unlike per-directory watches this holds no
// handle on subdirectories, so they can still be renamed or deleted. want is
// unused (filtering happens on events). The returned channel is closed once
// the handle is released after ctx is done.
func startDir(ctx context.Context, dir string, _ func(string) bool, out chan<- event) (<-chan struct{}, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, &os.PathError{Op: "watch", Path: dir, Err: err}
	}
	ioEvent, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	stopEvent, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(ioEvent)
		windows.CloseHandle(h)
		return nil, err
	}

	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		windows.SetEvent(stopEvent)
	}()
	go func() {
		defer close(done)
		defer windows.CloseHandle(stopEvent)
		defer windows.CloseHandle(ioEvent)
		defer windows.CloseHandle(h)
		readLoop(ctx, h, ioEvent, stopEvent, dir, out)
	}()
	return done, nil
}

func readLoop(ctx context.Context, h, ioEvent, stopEvent windows.Handle, dir string, out chan<- event) {
	// DWORD-aligned buffer (uint32 backing); 64 KiB is the limit for network shares.
	backing := make([]uint32, 16*1024)
	buf := unsafe.Slice((*byte)(unsafe.Pointer(&backing[0])), 4*len(backing))
	ov := new(windows.Overlapped)

	send := func(ev event) bool {
		select {
		case out <- ev:
			return true
		case <-ctx.Done():
			return false
		}
	}

	for {
		*ov = windows.Overlapped{HEvent: ioEvent}
		windows.ResetEvent(ioEvent)
		err := windows.ReadDirectoryChanges(h, &buf[0], uint32(len(buf)), true, notifyFilter, nil, ov, 0)
		if err != nil {
			// Directory gone or handle unusable: report it so the app knows
			// auto-refresh stopped.
			send(event{err: &os.PathError{Op: "watch", Path: dir, Err: err}})
			return
		}
		which, err := windows.WaitForMultipleObjects([]windows.Handle{ioEvent, stopEvent}, false, windows.INFINITE)
		if err != nil || which != windows.WAIT_OBJECT_0 {
			// Stop requested: cancel the pending read and wait for it to finish
			// so the kernel no longer references buf/ov.
			windows.CancelIoEx(h, ov)
			var n uint32
			windows.GetOverlappedResult(h, ov, &n, true)
			return
		}
		var n uint32
		if err := windows.GetOverlappedResult(h, ov, &n, false); err != nil {
			if err == windows.ERROR_NOTIFY_ENUM_DIR {
				if !send(event{overflow: true}) {
					return
				}
				continue
			}
			send(event{err: &os.PathError{Op: "watch", Path: dir, Err: err}})
			return
		}
		if n == 0 { // buffer overflow: changes were lost
			if !send(event{overflow: true}) {
				return
			}
			continue
		}
		for _, ev := range parseNotify(buf[:n], dir) {
			if !send(ev) {
				return
			}
		}
	}
}

// parseNotify decodes a FILE_NOTIFY_INFORMATION chain. Names are UTF-16 and
// relative to dir.
func parseNotify(b []byte, dir string) []event {
	var evs []event
	for off := 0; off+12 <= len(b); {
		next := int(binary.LittleEndian.Uint32(b[off:]))
		action := binary.LittleEndian.Uint32(b[off+4:])
		nameLen := int(binary.LittleEndian.Uint32(b[off+8:]))
		start := off + 12
		if start+nameLen > len(b) {
			break
		}
		u := make([]uint16, nameLen/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(b[start+2*i:])
		}
		name := string(utf16.Decode(u))
		evs = append(evs, event{
			path:  filepath.Join(dir, name),
			write: action == windows.FILE_ACTION_MODIFIED,
		})
		if next == 0 {
			break
		}
		off += next
	}
	return evs
}
