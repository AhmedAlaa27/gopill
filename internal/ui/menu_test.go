package ui

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/font/gofont"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/AhmedAlaa27/gopill/internal/media"
)

func TestMenuOnRightClick(t *testing.T) {
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	// The play button is in the middle of the card's button row.
	const playX, playY = 194, 300
	for name, c := range map[string]struct {
		button pointer.Buttons
		at     f32.Point
		want   Action
	}{
		"right, background":  {pointer.ButtonSecondary, f32.Pt(40, 100), ActSettings},
		"right, play button": {pointer.ButtonSecondary, f32.Pt(playX, playY), ActSettings},
		"left, background":   {pointer.ButtonPrimary, f32.Pt(40, 100), ActNone},
		"left, play button":  {pointer.ButtonPrimary, f32.Pt(playX, playY), ActPlayPause},
		"right, outside":     {pointer.ButtonSecondary, f32.Pt(5, 385), ActNone},
	} {
		t.Run(name, func(t *testing.T) {
			m, v := NewModel(), &View{}
			m.SetPlayer(true, at(0))
			m.Hover(true, at(0))
			m.Tick(at(s))
			var r input.Router
			var ops op.Ops
			frame := func() Action {
				ops.Reset()
				gtx := layout.Context{Ops: &ops, Source: r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
					Constraints: layout.Exact(image.Pt(388, 390))}
				act := v.Layout(gtx, th, m, media.State{Player: "p"}, nil, at(s))
				r.Frame(&ops)
				return act
			}
			frame()
			r.Queue(
				pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: c.button, Position: c.at},
				pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: c.at},
			)
			if got := frame(); got != c.want {
				t.Errorf("got action %d, want %d", got, c.want)
			}
		})
	}
}
