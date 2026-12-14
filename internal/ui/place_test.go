package ui

import (
	"image"
	"testing"
)

func TestPlaceInWindow(t *testing.T) {
	r := image.Rect
	cases := map[string]struct {
		place              Place
		win                image.Point
		strip, card, input image.Rectangle
	}{
		"top":          {Place{}, win, r(84, 0, 304, 2), r(24, 8, 364, 358), r(24, 0, 364, 358)},
		"top left":     {Place{Side: -1}, win, r(0, 0, 220, 2), r(8, 8, 348, 358), r(0, 0, 348, 358)},
		"top right":    {Place{Side: 1}, win, r(168, 0, 388, 2), r(40, 8, 380, 358), r(40, 0, 388, 358)},
		"bottom":       {Place{Bottom: true}, win, r(84, 388, 304, 390), r(24, 32, 364, 382), r(24, 32, 364, 390)},
		"bottom left":  {Place{Side: -1, Bottom: true}, win, r(0, 388, 220, 390), r(8, 32, 348, 382), r(0, 32, 348, 390)},
		"bottom right": {Place{Side: 1, Bottom: true}, win, r(168, 388, 388, 390), r(40, 32, 380, 382), r(40, 32, 388, 390)},
		"lifted":       {Place{Lift: 40}, image.Pt(388, 430), r(84, 0, 304, 2), r(24, 48, 364, 398), r(24, 0, 364, 398)},
		"bottom lifted": {Place{Bottom: true, Lift: 40}, image.Pt(388, 430), r(84, 428, 304, 430), r(24, 32, 364, 382),
			r(24, 32, 364, 430)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m := NewModel()
			m.Place = c.place
			m.Tick(at(0))
			strip := m.Input(c.win, dp)
			if strip != c.strip || m.Rect(c.win, dp) != c.strip {
				t.Errorf("strip %v, drawn %v; want %v", strip, m.Rect(c.win, dp), c.strip)
			}
			m.ShowPeek(Peek{}, at(0))
			m.Tick(at(s))
			// Anywhere the pointer can open it from must keep it open, or it opens and closes in a loop.
			if in := m.Input(c.win, dp); !strip.In(in) {
				t.Errorf("peek input %v leaves out some of the strip %v", in, strip)
			}
			m.SetPlayer(true, at(s))
			m.Dismiss(at(s))
			m.Hover(true, at(s))
			m.Tick(at(2 * s))
			if got := m.Rect(c.win, dp); got != c.card {
				t.Errorf("card %v, want %v", got, c.card)
			}
			if in := m.Input(c.win, dp); in != c.input || !strip.In(in) {
				t.Errorf("card input %v, want %v", in, c.input)
			}
		})
	}
}

func TestOrigin(t *testing.T) {
	mon := image.Rect(1920, 0, 3840, 1080)
	cases := map[string]struct {
		place Place
		want  image.Point
	}{
		"top":           {Place{}, image.Pt(2686, 0)},
		"left":          {Place{Side: -1}, image.Pt(1920, 0)},
		"left in":       {Place{Side: -1, OffX: 100}, image.Pt(2020, 0)},
		"right in":      {Place{Side: 1, OffX: 100}, image.Pt(3352, 0)},
		"bottom":        {Place{Bottom: true}, image.Pt(2686, 690)},
		"centre, right": {Place{OffX: 100}, image.Pt(2786, 0)},
		"off the left":  {Place{OffX: -1000}, image.Pt(1920, 0)},
		"off the right": {Place{OffX: 1000}, image.Pt(3452, 0)},
	}
	for name, c := range cases {
		if got := c.place.Origin(mon, win); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
	if got := (Place{Side: -1, OffX: 100}).Origin(mon, win.Mul(2)); got != image.Pt(2120, 0) {
		t.Errorf("at 200 %% scale: %v", got)
	}
}

func TestClockOff(t *testing.T) {
	m := NewModel()
	m.NoClock = true
	m.Hover(true, at(0))
	if m.Phase() != Hidden {
		t.Fatal("opened with nothing to show")
	}
	m.Hover(false, at(0))
	m.ShowPeek(Peek{}, at(0))
	if m.Phase() != Peeking {
		t.Fatal("peeks must still show")
	}
	m.Dismiss(at(0))
	m.SetPlayer(true, at(0))
	m.Hover(true, at(0))
	if m.Phase() != Card {
		t.Fatal("card must open for a player")
	}
	m.SetPlayer(false, at(s)) // player quits while the card is open
	if m.Phase() != Hidden {
		t.Fatal("empty card left open")
	}
}
