package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/font/gofont"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/AhmedAlaa27/gopill/internal/media"
)

func TestTimeAndDate(t *testing.T) {
	for in, want := range map[string][2]string{
		"2026-12-14T14:32:59Z": {"2:32 PM", "Monday, 14 December"},
		"2026-03-01T00:05:00Z": {"12:05 AM", "Sunday, 1 March"},
		"2026-03-01T12:00:00Z": {"12:00 PM", "Sunday, 1 March"},
	} {
		now, err := time.Parse(time.RFC3339, in)
		if err != nil {
			t.Fatal(err)
		}
		if tm, date := timeAndDate(now); tm != want[0] || date != want[1] {
			t.Errorf("%s: got %q, %q", in, tm, date)
		}
	}
}

// An open clock must redraw when the minute changes, and not before.
func TestClockRedrawsOnTheMinute(t *testing.T) {
	var r input.Router
	var ops op.Ops
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	gtx := layout.Context{Ops: &ops, Source: r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(320, 40))}
	now := time.Date(2026, 12, 14, 14, 32, 59, 5e8, time.UTC)
	act := ActNone
	(&View{}).card(gtx, th, media.State{}, nil, now, &act)
	if at, ok := r.WakeupTime(); !ok || !at.Equal(time.Date(2026, 12, 14, 14, 33, 0, 0, time.UTC)) {
		t.Fatalf("next redraw %v, %v", at, ok)
	}
}
