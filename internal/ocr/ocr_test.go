package ocr

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

func needTesseract(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("tesseract"); err != nil {
		t.Skip("tesseract not installed")
	}
}

// fake puts a shell script named tesseract on an otherwise empty PATH.
func fake(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tesseract"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

// picture is a white PNG with s in black.
func picture(t *testing.T, s string) []byte {
	t.Helper()
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: 32, DPI: 72})
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewGray(image.Rect(0, 0, 600, 80))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	d := font.Drawer{Dst: img, Src: image.NewUniform(color.Black), Face: face, Dot: fixed.P(20, 50)}
	d.DrawString(s)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestText(t *testing.T) {
	needTesseract(t)
	got, err := Text(t.Context(), picture(t, "Hello gopill 42"))
	if err != nil || got != "Hello gopill 42" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestTextBlank(t *testing.T) {
	needTesseract(t)
	if got, err := Text(t.Context(), picture(t, "")); err != nil || got != "" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestTextBadImage(t *testing.T) {
	needTesseract(t)
	for _, img := range [][]byte{[]byte("not an image"), nil} {
		if got, err := Text(t.Context(), img); err == nil {
			t.Errorf("%q: got %q, want an error", img, got)
		}
	}
}

func TestTextTimeout(t *testing.T) {
	fake(t, "exec /bin/sleep 5")
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := Text(ctx, nil); err == nil {
		t.Error("want an error")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %v", d)
	}
}

func TestAvailable(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if Available() {
		t.Error("available with an empty PATH")
	}
	fake(t, "exit 0")
	if !Available() {
		t.Error("not available though installed")
	}
}

func TestLangs(t *testing.T) {
	const head = "List of available languages in \"/usr/share/tessdata/\" (3):\n"
	for in, want := range map[string]string{
		head + "ara\neng\nosd\n": "ara+eng",
		head + "eng\nosd\n":      "eng",
		head + "osd\n":           "",
		"":                       "",
	} {
		if got := langs(in); got != want {
			t.Errorf("langs(%q) = %q, want %q", in, got, want)
		}
	}
}
