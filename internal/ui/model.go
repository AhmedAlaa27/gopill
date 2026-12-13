// Package ui holds gopill's state machine and drawing.
package ui

import (
	"image"
	"math"
	"time"

	"gioui.org/unit"
)

// Phase is what the window shows.
type Phase int

const (
	Hidden Phase = iota
	Peeking
	Card
)

// PeekKind is what triggered a peek.
type PeekKind int

const (
	PeekTrack PeekKind = iota
	PeekText
	PeekImage
	PeekScreenshot
)

// Peek is a short pop-up.
type Peek struct {
	Kind       PeekKind
	Title      string      // e.g. "Copied", "Screenshot", track title
	Detail     string      // preview text / artist
	Thumb      image.Image // nil for text/track
	OpenTarget string      // "" = no Open button; for PeekImage set lazily by main
}

const (
	peekFor  = 3 * time.Second
	mergeFor = time.Second
	animFor  = 180 * time.Millisecond
	stripW   = 220 // px
	stripH   = 2   // px
	peekW    = unit.Dp(320)
	peekH    = unit.Dp(56)
)

// Model decides phase, peek and the animated rect. Time is always passed in.
type Model struct {
	phase   Phase
	peek    Peek
	peekAt  time.Time
	hover   bool
	expiry  time.Time // zero while paused or not peeking
	now     time.Time // last Tick
	from    image.Rectangle
	last    image.Rectangle // last rect returned by Rect
	changed time.Time       // last phase change
}

func NewModel() *Model { return &Model{} }

func (m *Model) Phase() Phase { return m.phase }
func (m *Model) Peek() Peek   { return m.peek }

// Expiry is when the current peek hides; zero if none is pending.
func (m *Model) Expiry() time.Time { return m.expiry }

func (m *Model) setPhase(p Phase, now time.Time) {
	if p == m.phase {
		return
	}
	m.phase, m.from, m.changed = p, m.last, now
}

// Hover reports the pointer entering or leaving the input region.
func (m *Model) Hover(in bool, now time.Time) {
	m.hover = in
	switch m.phase {
	case Hidden:
		if in {
			m.setPhase(Card, now)
		}
	case Card:
		if !in {
			m.setPhase(Hidden, now)
		}
	case Peeking:
		if in {
			m.expiry = time.Time{}
		} else {
			m.expiry = now.Add(peekFor)
		}
	}
}

// ShowPeek shows p unless the card is open or p is the clipboard half of a screenshot.
func (m *Model) ShowPeek(p Peek, now time.Time) {
	if m.phase == Card {
		return
	}
	if m.phase == Peeking && m.peek.Kind == PeekScreenshot && p.Kind == PeekImage && now.Sub(m.peekAt) <= mergeFor {
		return
	}
	m.peek, m.peekAt = p, now
	m.expiry = time.Time{}
	if !m.hover {
		m.expiry = now.Add(peekFor)
	}
	m.setPhase(Peeking, now)
}

// Dismiss hides the current peek now (after its Open was clicked); the card is unaffected.
func (m *Model) Dismiss(now time.Time) {
	if m.phase == Peeking {
		m.expiry = time.Time{}
		m.setPhase(Hidden, now)
	}
}

// Tick advances time and expires the peek; it reports whether the rect is still animating.
func (m *Model) Tick(now time.Time) (animating bool) {
	m.now = now
	if m.phase == Peeking && !m.expiry.IsZero() && !now.Before(m.expiry) {
		m.expiry = time.Time{}
		m.setPhase(Hidden, now)
	}
	return !m.changed.IsZero() && now.Sub(m.changed) < animFor
}

// Rect is the current animated rect in a window of size win.
func (m *Model) Rect(win image.Point, dp func(unit.Dp) int) image.Rectangle {
	var to image.Rectangle
	switch m.phase {
	case Hidden:
		to = image.Rect((win.X-stripW)/2, 0, (win.X+stripW)/2, stripH)
	case Peeking:
		w := dp(peekW)
		to = image.Rect((win.X-w)/2, 0, (win.X+w)/2, dp(peekH))
	case Card:
		to = image.Rectangle{Max: win}
	}
	t := float32(1)
	if !m.from.Empty() {
		t = min(1, max(0, float32(m.now.Sub(m.changed))/float32(animFor)))
	}
	e := 1 - (1-t)*(1-t)*(1-t) // ease-out cubic
	l := func(a, b int) int { return a + int(math.Round(float64(float32(b-a)*e))) }
	m.last = image.Rect(l(m.from.Min.X, to.Min.X), l(m.from.Min.Y, to.Min.Y), l(m.from.Max.X, to.Max.X), l(m.from.Max.Y, to.Max.Y))
	return m.last
}
