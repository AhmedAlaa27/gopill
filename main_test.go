package main

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/AhmedAlaa27/gopill/internal/ui"
)

func TestReadResult(t *testing.T) {
	for _, c := range []struct {
		name      string
		r         readDone
		now       uint64
		text, msg string
	}{
		{"text", readDone{3, "hi", nil}, 3, "hi", ""},
		{"blank", readDone{3, "", nil}, 3, "", "No text found"},
		{"failed", readDone{3, "", errors.New("x")}, 3, "", "Couldn't read text"},
		{"newer copy wins", readDone{3, "hi", nil}, 4, "", ""},
		{"newer copy hides failure", readDone{3, "", errors.New("x")}, 4, "", ""},
	} {
		if text, msg := c.r.result(c.now); text != c.text || msg != c.msg {
			t.Errorf("%s: got %q, %q", c.name, text, msg)
		}
	}
}

func TestReadImageMissingFile(t *testing.T) {
	p := ui.Peek{Kind: ui.PeekScreenshot, OpenTarget: filepath.Join(t.TempDir(), "gone.png")}
	if _, err := readImage(p, nil); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want not-exist", err)
	}
}
