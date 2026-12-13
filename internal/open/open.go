// Package open decides what a peek's Open button opens, and opens it with xdg-open.
package open

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const keepClips = 5

// TextTarget is what copied text s can open: an http(s) URL, or an existing file or folder
// (absolute path or file:// URI) that is not executable and not a .desktop launcher.
func TextTarget(s string) (target string, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s, "\r\n") {
		return "", false
	}
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		u, err := url.Parse(s)
		if err != nil || u.Host == "" {
			return "", false
		}
		return s, true
	}
	if strings.HasPrefix(s, "file://") {
		u, err := url.Parse(s)
		if err != nil || (u.Host != "" && u.Host != "localhost") {
			return "", false
		}
		s = u.Path
	}
	if !strings.HasPrefix(s, "/") {
		return "", false
	}
	p := filepath.Clean(s)
	fi, err := os.Stat(p)
	switch {
	case err != nil:
		return "", false
	case fi.IsDir():
		return p, true
	case !fi.Mode().IsRegular(), fi.Mode().Perm()&0o111 != 0, strings.EqualFold(filepath.Ext(p), ".desktop"):
		return "", false
	}
	return p, true
}

// SaveClipPNG writes a copied image to dir/clip-<sha256>.png (dir 0700, file 0600) and keeps
// only the newest keepClips such files.
func SaveClipPNG(dir string, png []byte) (path string, err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	sum := sha256.Sum256(png)
	path = filepath.Join(dir, "clip-"+hex.EncodeToString(sum[:])+".png")
	if err := os.WriteFile(path, png, 0o600); err != nil {
		return "", err
	}
	old, _ := filepath.Glob(filepath.Join(dir, "clip-*.png"))
	mtime := func(p string) int64 {
		fi, err := os.Stat(p)
		if err != nil {
			return 0
		}
		return fi.ModTime().UnixNano()
	}
	slices.SortFunc(old, func(a, b string) int { return cmp.Compare(mtime(b), mtime(a)) })
	for _, p := range old[min(keepClips, len(old)):] {
		if p != path {
			os.Remove(p)
		}
	}
	return path, nil
}

// Launch opens target with the default app. No shell; target must be an absolute path or an
// http(s) URL, so it can never be read as an option.
func Launch(target string) error {
	if !strings.HasPrefix(target, "/") && !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		return errors.New("open: refusing target " + target)
	}
	cmd := exec.Command("xdg-open", target)
	cmd.Env = childEnv(os.Environ())
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // reap
	return nil
}

// childEnv drops EGL_PLATFORM: it is set only for gopill's own Gio window.
func childEnv(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(kv string) bool { return strings.HasPrefix(kv, "EGL_PLATFORM=") })
}
