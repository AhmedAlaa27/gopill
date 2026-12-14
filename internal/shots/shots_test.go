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

func TestWatchDirRemoved(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Screenshots")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	errc := make(chan error, 1)
	go func() { errc <- Watch(context.Background(), dir, make(chan string)) }()
	time.Sleep(50 * time.Millisecond)
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-errc:
		if err == nil {
			t.Fatal("Watch returned nil after its folder vanished")
		}
	case <-time.After(time.Second):
		t.Fatal("Watch kept running on a removed folder: the watch is dead, it must return so the caller re-watches")
	}
}

func TestWatchDirMatchesName(t *testing.T) {
	dir, out := t.TempDir(), make(chan string, 4)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go WatchDir(ctx, dir, func(name string) bool { return name == "config.json" }, out)
	time.Sleep(50 * time.Millisecond)
	tmp, p := filepath.Join(dir, ".config-1"), filepath.Join(dir, "config.json")
	for _, n := range []string{filepath.Join(dir, "other.json"), tmp} {
		if err := os.WriteFile(n, nil, 0o644); err != nil {
			t.Fatal(err)
		}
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
}
