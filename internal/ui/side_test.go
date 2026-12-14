package ui

import (
	"image"
	"testing"
)

// In the middle of a side edge the hover strip is upright, and taller than a peek.
func TestPlaceOnSide(t *testing.T) {
	r := image.Rect
	cases := map[string]struct {
		place                    Place
		win                      image.Point
		strip, peek, card, input image.Rectangle
	}{
		"left": {Place{Side: -1, Middle: true}, win,
			r(0, 85, 2, 305), r(8, 175, 328, 215), r(8, 20, 348, 370), r(0, 20, 348, 370)},
		"right": {Place{Side: 1, Middle: true}, win,
			r(386, 85, 388, 305), r(60, 175, 380, 215), r(40, 20, 380, 370), r(40, 20, 388, 370)},
		"left, lifted": {Place{Side: -1, Middle: true, Lift: 40}, image.Pt(428, 390),
			r(0, 85, 2, 305), r(48, 175, 368, 215), r(48, 20, 388, 370), r(0, 20, 388, 370)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m := NewModel()
			m.Place = c.place
			m.Tick(at(0))
			if w, h := c.place.Window(); int(w) != c.win.X || int(h) != c.win.Y {
				t.Errorf("window %v by %v, want %v", w, h, c.win)
			}
			if m.Strip(c.win) != c.strip || m.Input(c.win, dp) != c.strip {
				t.Errorf("strip %v, input %v; want %v", m.Strip(c.win), m.Input(c.win, dp), c.strip)
			}
			m.ShowPeek(Peek{}, at(0))
			m.Tick(at(s))
			if got := m.Rect(c.win, dp); got != c.peek {
				t.Errorf("peek %v, want %v", got, c.peek)
			}
			m.SetPlayer(true, at(s))
			m.Dismiss(at(s))
			m.Hover(true, at(s))
			m.Tick(at(2 * s))
			if got, in := m.Rect(c.win, dp), m.Input(c.win, dp); got != c.card || in != c.input {
				t.Errorf("card %v, input %v; want %v, %v", got, in, c.card, c.input)
			}
		})
	}
}

func TestWindowOfTopAndBottom(t *testing.T) {
	if w, h := (Place{Lift: 40}).Window(); w != 388 || h != 430 {
		t.Errorf("%v by %v", w, h)
	}
}

func TestOriginOnSide(t *testing.T) {
	mon := image.Rect(1920, 100, 3840, 1180)
	for name, c := range map[string]struct {
		place Place
		win   image.Point
		want  image.Point
	}{
		"left":       {Place{Side: -1, Middle: true}, win, image.Pt(1920, 445)},
		"right":      {Place{Side: 1, Middle: true}, win, image.Pt(3452, 445)},
		"down":       {Place{Side: 1, Middle: true, OffX: 100}, win, image.Pt(3452, 545)},
		"above it":   {Place{Side: -1, Middle: true, OffX: -500}, win, image.Pt(1920, 100)},
		"below it":   {Place{Side: -1, Middle: true, OffX: 500}, win, image.Pt(1920, 790)},
		"2x, lifted": {Place{Side: -1, Middle: true, OffX: 50, Lift: 40}, image.Pt(856, 780), image.Pt(1920, 350)},
	} {
		if got := c.place.Origin(mon, c.win); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
