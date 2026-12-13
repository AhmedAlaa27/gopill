package open

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestTextTarget(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "a b é.txt")
	script := filepath.Join(dir, "run.sh")
	desktop := filepath.Join(dir, "app.desktop")
	for p, mode := range map[string]os.FileMode{plain: 0o644, script: 0o755, desktop: 0o644} {
		if err := os.WriteFile(p, nil, mode); err != nil {
			t.Fatal(err)
		}
	}
	fileURI := (&url.URL{Scheme: "file", Path: plain}).String()

	cases := []struct {
		in, want string
		ok       bool
	}{
		{"https://go.dev/doc", "https://go.dev/doc", true},
		{"  http://x  ", "http://x", true},
		{"ftp://x", "", false},
		{"go.dev", "", false},
		{"https://", "", false},
		{"-rf", "", false},
		{"~/x", "", false},
		{"rel/path", "", false},
		{"/no/such/file", "", false},
		{plain, plain, true},
		{fileURI, plain, true},
		{script, "", false},
		{desktop, "", false},
		{dir, dir, true},
		{dir + "/./", dir, true},
		{"https://a\nhttps://b", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := TextTarget(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("TextTarget(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestSaveClipPNGKeepsFive(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gopill")
	var paths []string
	for i := range 7 {
		p, err := SaveClipPNG(dir, []byte(fmt.Sprint("png", i)))
		if err != nil {
			t.Fatal(err)
		}
		// mtime resolution: make the order unambiguous
		mt := time.Unix(1000+int64(i), 0)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	p, err := SaveClipPNG(dir, []byte("png6"))
	if err != nil || p != paths[6] {
		t.Fatalf("same bytes: %q %v, want %q", p, err, paths[6])
	}
	left, _ := filepath.Glob(filepath.Join(dir, "clip-*.png"))
	slices.Sort(left)
	want := slices.Clone(paths[2:])
	slices.Sort(want)
	if !slices.Equal(left, want) {
		t.Fatalf("left %v\nwant %v", left, want)
	}
	if fi, _ := os.Stat(paths[6]); fi.Mode().Perm() != 0o600 {
		t.Fatalf("file mode %v", fi.Mode().Perm())
	}
	if fi, _ := os.Stat(dir); fi.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v", fi.Mode().Perm())
	}
}

func TestChildEnvDropsEGL(t *testing.T) {
	if got := childEnv([]string{"A=1", "EGL_PLATFORM=x11"}); !slices.Equal(got, []string{"A=1"}) {
		t.Fatalf("got %v", got)
	}
}

func TestLaunchRejects(t *testing.T) {
	for _, s := range []string{"-x", "rel", "", "ftp://x"} {
		if err := Launch(s); err == nil {
			t.Errorf("Launch(%q) = nil", s)
		}
	}
}
