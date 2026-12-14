package settings

import (
	"image"
	"testing"

	"gioui.org/font/gofont"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/AhmedAlaa27/gopill/internal/config"
)

// Offsets set by hand may fall between the sliders' steps; only moving a slider may change them.
func TestFormKeepsWhatIsNotTouched(t *testing.T) {
	c := config.Config{Position: "bottom-left", OffsetX: 37, OffsetY: 13}
	f := newForm(c)
	if got := f.config(); got != c {
		t.Fatalf("got %+v", got)
	}
	var r input.Router
	var ops op.Ops
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	gtx := layout.Context{Ops: &ops, Source: r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(400, 600))}
	for range 2 {
		if f.layout(gtx, th) {
			t.Fatal("saved by itself")
		}
		r.Frame(&ops)
		ops.Reset()
	}
	if got := f.config(); got != c {
		t.Fatalf("after drawing: %+v", got)
	}
	if got := newForm(config.Default()).config(); got != config.Default() {
		t.Fatalf("defaults: %+v", got)
	}
}

func TestSliders(t *testing.T) {
	f := newForm(config.Default())
	for v, want := range map[float32]int{0: -1000, 0.5: 0, 0.6234: 250, 1: 1000} {
		if f.slideX(v); f.config().OffsetX != want {
			t.Errorf("centre, %v: %d, want %d", v, f.config().OffsetX, want)
		}
	}
	for v, want := range map[float32]int{0: 0, 0.5: 100, 0.512: 100, 1: 200} {
		if f.slideY(v); f.config().OffsetY != want {
			t.Errorf("edge, %v: %d, want %d", v, f.config().OffsetY, want)
		}
	}
	f.setPosition("top-left")
	if f.slideX(0.5); f.config().OffsetX != 500 {
		t.Errorf("left: %d", f.config().OffsetX)
	}
}

func TestSideDropsNegativeOffset(t *testing.T) {
	for in, want := range map[int]int{-200: 0, 200: 200} {
		c := config.Default()
		c.OffsetX = in
		f := newForm(c)
		f.setPosition("top-left")
		if got := f.config(); got.OffsetX != want || got.Position != "top-left" {
			t.Errorf("%d: %+v", in, got)
		}
	}
}
