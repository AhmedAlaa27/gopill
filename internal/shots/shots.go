// Package shots reports new screenshots via inotify.
package shots

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Dir is the screenshot folder: XDG_PICTURES_DIR from user-dirs.dirs + "Screenshots",
// falling back to ~/Pictures/Screenshots.
func Dir(home string, userDirs []byte) string {
	pics := filepath.Join(home, "Pictures")
	for line := range bytes.Lines(userDirs) {
		v, ok := strings.CutPrefix(strings.TrimSpace(string(line)), "XDG_PICTURES_DIR=")
		if !ok {
			continue
		}
		v = strings.Trim(v, `"`)
		if rest, ok := strings.CutPrefix(v, "$HOME"); ok {
			v = home + rest
		}
		if filepath.IsAbs(v) {
			pics = v
		}
	}
	return filepath.Join(pics, "Screenshots")
}

// Watch sends the path of each .png finished in dir (written or renamed in), skipping
// dotfiles. dir must exist. It returns ctx.Err() when ctx ends, or an error if dir goes away.
func Watch(ctx context.Context, dir string, out chan<- string) error {
	return WatchDir(ctx, dir, func(name string) bool {
		return !strings.HasPrefix(name, ".") && strings.EqualFold(filepath.Ext(name), ".png")
	}, out)
}

// WatchDir is Watch for the files whose name matches.
func WatchDir(ctx context.Context, dir string, match func(name string) bool, out chan<- string) error {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), "inotify") // non-blocking fd: reads go through the poller, Close unblocks them
	defer f.Close()
	if _, err := unix.InotifyAddWatch(fd, dir, unix.IN_CLOSE_WRITE|unix.IN_MOVED_TO); err != nil {
		return &os.PathError{Op: "inotify_add_watch", Path: dir, Err: err}
	}
	stop := context.AfterFunc(ctx, func() { f.Close() })
	defer stop()

	buf := make([]byte, 64*(unix.SizeofInotifyEvent+unix.NAME_MAX+1))
	for {
		n, err := f.Read(buf)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		for off := 0; off+unix.SizeofInotifyEvent <= n; {
			ev := (*unix.InotifyEvent)(unsafe.Pointer(&buf[off]))
			start := off + unix.SizeofInotifyEvent
			off = start + int(ev.Len)
			if ev.Mask&unix.IN_IGNORED != 0 { // dir deleted or unmounted: this watch is dead
				return &os.PathError{Op: "inotify", Path: dir, Err: os.ErrNotExist}
			}
			name := string(bytes.TrimRight(buf[start:off], "\x00"))
			if name == "" || !match(name) {
				continue
			}
			select {
			case out <- filepath.Join(dir, name):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
}
