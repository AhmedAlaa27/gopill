package ui

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"
	"time"
)

func TestSeekAt(t *testing.T) {
	const l = 200 * time.Second
	cases := []struct {
		x, w int
		want time.Duration
	}{
		{0, 100, 0},
		{50, 100, 100 * time.Second},
		{100, 100, l},
		{-5, 100, 0},
		{130, 100, l},
		{10, 0, 0},
	}
	for _, c := range cases {
		if got := seekAt(c.x, c.w, l); got != c.want {
			t.Errorf("seekAt(%d, %d) = %v, want %v", c.x, c.w, got, c.want)
		}
	}
}

// onWhite is the luminance of layers drawn by Gio (which blends in linear light) in a window over
// something white (which the desktop blends in sRGB).
func onWhite(layers ...color.NRGBA) float64 {
	var r, g, b, a float64
	for _, l := range layers {
		la := float64(l.A) / 255
		lr, lg, lb := linear(l)
		r, g, b, a = lr*la+r*(1-la), lg*la+g*(1-la), lb*la+b*(1-la), la+a*(1-la)
	}
	ch := func(v float64) float64 { return toLinear(math.Min(1, toSRGB(v)+1-a)) }
	return luminance(ch(r), ch(g), ch(b))
}

func TestColoursStayReadable(t *testing.T) {
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	contrast := func(a, b float64) float64 { return (max(a, b) + 0.05) / (min(a, b) + 0.05) }
	for _, c := range []color.NRGBA{white, {R: 255, G: 230, A: 255}, {R: 255, A: 255}, {B: 255, A: 255}, {A: 255}} {
		glass, scrim := tint(c), tint(c)
		glass.A, scrim.A = bgA, scrimA
		var card []color.NRGBA // worst case: white window behind the card
		for range shadowN {
			card = append(card, color.NRGBA{A: shadowA})
		}
		card = append(card, glass)
		on := func(fg color.NRGBA) float64 { return onWhite(append(card[:len(card):len(card)], fg)...) }
		if got := contrast(on(dimColor), onWhite(card...)); got < 4.5 {
			t.Errorf("%v: dim text on card %.1f", c, got)
		}
		if got := contrast(on(accent(c)), onWhite(card...)); got < 3 {
			t.Errorf("%v: wave %.1f", c, got)
		}
		peek := append(card[:shadowN:shadowN], alpha(nearBlack, bgA), alpha(darken(c, glowL), glowA), alpha(darken(c, glowL), glowA))
		if got := contrast(onWhite(append(peek, dimColor)...), onWhite(peek...)); got < 4.5 {
			t.Errorf("%v: dim text on peek glow %.1f", c, got)
		}
		if got := contrast(onWhite(fgColor), onWhite(darken(c, openL))); got < 4.5 {
			t.Errorf("%v: Open %.1f", c, got)
		}
		// worst case: white cover under the fade
		if got := contrast(onWhite(white, scrim, scrim, dimColor), onWhite(white, scrim, scrim)); got < 4.5 {
			t.Errorf("%v: artist on cover %.1f", c, got)
		}
	}
}

func TestAverage(t *testing.T) {
	red := color.NRGBA{R: 200, A: 255}
	img := image.NewNRGBA(image.Rect(5, 5, 45, 45))
	draw.Draw(img, img.Bounds(), image.NewUniform(red), image.Point{}, draw.Src)
	if got := average(img); got != red {
		t.Errorf("solid: %v", got)
	}
	for _, img := range []image.Image{nil, image.NewNRGBA(image.Rectangle{})} {
		if got := average(img); got != nearBlack {
			t.Errorf("no pixels: %v", got)
		}
	}
}

func TestPlayerName(t *testing.T) {
	for in, want := range map[string]string{
		"org.mpris.MediaPlayer2.spotify":               "Spotify",
		"org.mpris.MediaPlayer2.firefox.instance_1_23": "Firefox",
		"org.mpris.MediaPlayer2.":                      "",
		"":                                             "",
	} {
		if got := playerName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestTitleLeavesRoomForDetail(t *testing.T) {
	if got := titleMax(300, "Artist"); got != 195 { // 65 %
		t.Errorf("with detail: %d", got)
	}
	if got := titleMax(300, ""); got != 300 {
		t.Errorf("alone: %d", got)
	}
}

func TestWaveEasesAfterLongIdle(t *testing.T) {
	amp := ease(0, time.Minute, true) // first frame after a pause: nothing was drawn meanwhile
	if amp <= 0 || amp > 0.2 {
		t.Fatalf("first frame jumped to %v", amp)
	}
	for range 15 {
		amp = ease(amp, 16*time.Millisecond, true)
	}
	if amp != 1 {
		t.Fatalf("not up after 15 frames: %v", amp)
	}
	for range 15 {
		amp = ease(amp, 16*time.Millisecond, false)
	}
	if amp != 0 {
		t.Fatalf("not flat after 15 frames: %v", amp)
	}
}
