package shots

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDirFromUserDirs(t *testing.T) {
	ud := []byte("# comment\nXDG_DESKTOP_DIR=\"$HOME/Desktop\"\nXDG_PICTURES_DIR=\"$HOME/Bilder\"\n")
	if got := Dir("/h", ud); got != "/h/Bilder/Screenshots" {
		t.Fatalf("got %q", got)
	}
}

func TestDirFallback(t *testing.T) {
	if got := Dir("/h", nil); got != "/h/Pictures/Screenshots" {
		t.Fatalf("got %q", got)
	}
}

func watch(t *testing.T) (string, <-chan string) {
	t.Helper()
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	out := make(chan string, 8)
	errc := make(chan error, 1)
	go func() { errc <- Watch(ctx, dir, out) }()
	t.Cleanup(func() {
		cancel()
		if err := <-errc; err != nil && err != context.Canceled {
			t.Errorf("Watch: %v", err)
		}
	})
	time.Sleep(50 * time.Millisecond) // let the watch start
	return dir, out
}

func TestWatchNewPNG(t *testing.T) {
	dir, out := watch(t)
	p := filepath.Join(dir, "a.png")
	if err := os.WriteFile(p, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-out:
		if got != p {
			t.Fatalf("got %q", got)
		}
	case <-time.After(time.Second):
		t.Fatal("no event")
	}
}

func TestWatchRename(t *testing.T) {
	dir, out := watch(t)
	tmp, p := filepath.Join(dir, ".a.png.tmp"), filepath.Join(dir, "a.png")
	if err := os.WriteFile(tmp, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, p); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-out:
		if got != p {
			t.Fatalf("got %q", got)
		}
	case <-time.After(time.Second):
		t.Fatal("no event")
	}
	select {
	case got := <-out:
		t.Fatalf("second event %q", got)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestWatchIgnoresNonPNG(t *testing.T) {
	dir, out := watch(t)
	for _, n := range []string{"a.txt", "a.jpg"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case got := <-out:
		t.Fatalf("unexpected %q", got)
	case <-time.After(300 * time.Millisecond):
	}
}
