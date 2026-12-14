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
	PeekCharger
	PeekBattery
	PeekCritical
	PeekBluetooth
	PeekHeadset
)

// Peek is a short pop-up.
type Peek struct {
	Kind       PeekKind
	Title      string      // e.g. "Copied", "Screenshot", track title
	Detail     string      // preview text / artist
	Thumb      image.Image // nil for text/track
	OpenTarget string      // "" = no Open button; for PeekImage set lazily by main
	Busy       bool        // work in progress: stays until replaced, dismissed or busyFor is over
	Hold       bool        // stays until hovered or released, and returns after anything that covers it
}

// HasImage reports whether p is about an image, so its text can be copied.
func (p Peek) HasImage() bool { return p.Kind == PeekImage || p.Kind == PeekScreenshot }

const (
	peekFor  = 3 * time.Second
	busyFor  = 11 * time.Second // just over main's 10 s limit for reading an image
	mergeFor = time.Second
	openFor  = 350 * time.Millisecond
	closeFor = 220 * time.Millisecond
	stripW   = 220 // px
	stripH   = 2   // px

	// WinW and WinH are the window: the card plus room for edgeGap, shadow and overshoot.
	WinW, WinH   = unit.Dp(388), unit.Dp(390)
	cardW, cardH = unit.Dp(340), unit.Dp(350)
	peekW, peekH = unit.Dp(320), unit.Dp(40)
	edgeGap      = unit.Dp(8)
)

// Model decides phase, peek and the animated rect. Time is always passed in.
type Model struct {
	Place   Place // set before first use
	NoClock bool  // without a player there is no card; set before first use

	phase   Phase
	closing Phase // what was open before Hidden, still drawn while it closes
	player  bool  // something to show in the card
	peek    Peek
	peekAt  time.Time
	skipAt  time.Time // last SkipScreenshot
	held    *Peek     // the Hold peek not seen yet, on screen or covered
	hover   bool
	expiry  time.Time // zero while paused or not peeking
	now     time.Time // last Tick
	from    image.Rectangle
	fromA   float32         // opacity at changed
	last    image.Rectangle // last rect returned by Rect
	changed time.Time       // start of the last transition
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
	m.start(now)
	if p == Hidden {
		m.closing = m.phase
	}
	m.phase = p
}

// start begins a transition from what was last drawn.
func (m *Model) start(now time.Time) {
	m.from, m.fromA, m.changed = m.last, m.Opacity(), now
}

// SetPlayer reports whether there is a player; without one the card is only a small pill.
func (m *Model) SetPlayer(on bool, now time.Time) {
	if on == m.player {
		return
	}
	if m.phase == Card {
		m.start(now)
	}
	m.player = on
	if m.phase == Card && !on && m.NoClock {
		m.rest(now)
	}
}

// Shown is the phase to draw: while closing, the one that was open.
func (m *Model) Shown() Phase {
	if m.phase == Hidden && m.animating() {
		return m.closing
	}
	return m.phase
}

// Hover reports the pointer entering or leaving the input region.
func (m *Model) Hover(in bool, now time.Time) {
	m.hover = in
	switch m.phase {
	case Hidden:
		if in && (m.player || !m.NoClock) {
			m.setPhase(Card, now)
		}
	case Card:
		if !in {
			m.rest(now)
		}
	case Peeking:
		if m.peek.Hold { // seen: from here on a normal peek
			m.peek.Hold, m.held = false, nil
		}
		if in {
			m.expiry = time.Time{}
		} else {
			m.expiry = now.Add(m.peekTime())
		}
	}
}

// SkipScreenshot hides a new screenshot's clipboard half, already showing or still to come.
func (m *Model) SkipScreenshot(now time.Time) {
	m.skipAt = now
	if m.peek.Kind == PeekImage && now.Sub(m.peekAt) <= mergeFor {
		m.Dismiss(now)
	}
}

// ShowPeek shows p unless the card is open or p is the clipboard half of a screenshot.
func (m *Model) ShowPeek(p Peek, now time.Time) {
	if p.Hold {
		m.held = &p
	}
	if m.phase == Card {
		return
	}
	if p.Kind == PeekImage && now.Sub(m.skipAt) <= mergeFor {
		return
	}
	if m.phase == Peeking && m.peek.Kind == PeekScreenshot && p.Kind == PeekImage && now.Sub(m.peekAt) <= mergeFor {
		return
	}
	m.peek, m.peekAt = p, now
	m.expiry = time.Time{}
	if !m.hover && !p.Hold {
		m.expiry = now.Add(m.peekTime())
	}
	m.setPhase(Peeking, now)
}

// peekTime is how long the current peek stays once the pointer is off it.
func (m *Model) peekTime() time.Duration {
	if m.peek.Busy {
		return busyFor
	}
	return peekFor
}

// Dismiss hides the current peek now (Open was clicked, or its work was dropped); the card is unaffected.
func (m *Model) Dismiss(now time.Time) {
	if m.phase == Peeking {
		m.rest(now)
	}
}

// Release drops the waiting Hold peek, hiding it if it is on screen.
func (m *Model) Release(now time.Time) {
	m.held = nil
	if m.phase == Peeking && m.peek.Hold {
		m.setPhase(Hidden, now)
	}
}

// rest is where a finished peek or a closing card goes: the waiting Hold peek, else Hidden.
func (m *Model) rest(now time.Time) {
	m.expiry = time.Time{}
	if m.held == nil {
		m.setPhase(Hidden, now)
		return
	}
	m.peek, m.peekAt = *m.held, now
	m.setPhase(Peeking, now)
}

// Tick advances time and expires the peek; it reports whether the rect is still animating.
func (m *Model) Tick(now time.Time) (animating bool) {
	m.now = now
	if m.phase == Peeking && !m.expiry.IsZero() && !now.Before(m.expiry) {
		m.rest(now)
	}
	return m.animating()
}

// length is how long the current transition takes.
func (m *Model) length() time.Duration {
	if m.phase == Hidden {
		return closeFor
	}
	return openFor
}

func (m *Model) animating() bool {
	return !m.changed.IsZero() && m.now.Sub(m.changed) < m.length()
}

// progress of the current transition: 0 at its start, 1 when settled, slightly above 1 on overshoot.
func (m *Model) progress() float32 {
	if m.from.Empty() {
		return 1
	}
	t := min(1, max(0, float32(m.now.Sub(m.changed))/float32(m.length())))
	if m.phase == Hidden {
		return 1 - (1-t)*(1-t)*(1-t) // ease-out cubic
	}
	return spring(t)
}

// spring maps t in [0, 1] to the progress of a damped spring that overshoots by about 1.5 %.
func spring(t float32) float32 {
	if t >= 1 {
		return 1
	}
	const zeta, omega = 0.8, 24 // damping ratio; rad/s
	x := float64(t) * openFor.Seconds()
	damped := omega * math.Sqrt(1-zeta*zeta)
	sin, cos := math.Sincos(damped * x)
	return float32(1 - math.Exp(-zeta*omega*x)*(cos+zeta*omega/damped*sin))
}

// Opacity is the current opacity of everything drawn.
func (m *Model) Opacity() float32 {
	var to float32
	if m.phase != Hidden {
		to = 1
	}
	return m.fromA + (to-m.fromA)*min(1, m.progress())
}

// target is the settled rect of phase p.
func (m *Model) target(p Phase, win image.Point, dp func(unit.Dp) int) image.Rectangle {
	w, h := dp(cardW), dp(cardH)
	switch {
	case p == Hidden:
		return m.Place.strip(win)
	case p == Peeking || !m.player:
		w, h = dp(peekW), dp(peekH)
	}
	return m.Place.rect(win, w, h, dp(edgeGap), dp(edgeGap)+dp(m.Place.Lift))
}

// Rect is the current animated rect in a window of size win.
func (m *Model) Rect(win image.Point, dp func(unit.Dp) int) image.Rectangle {
	to, e := m.target(m.phase, win, dp), m.progress()
	l := func(a, b int) int { return a + int(math.Round(float64(float32(b-a)*e))) }
	m.last = image.Rect(l(m.from.Min.X, to.Min.X), l(m.from.Min.Y, to.Min.Y), l(m.from.Max.X, to.Max.X), l(m.from.Max.Y, to.Max.Y))
	return m.last
}

// Strip is where hovering opens the pill. It takes the mouse at all times: it can reach past Input,
// and a pill that closed there would open again at once.
func (m *Model) Strip(win image.Point) image.Rectangle { return m.Place.strip(win) }

// Input is Rect extended to the screen edge, so the pointer can cross edgeGap without leaving.
func (m *Model) Input(win image.Point, dp func(unit.Dp) int) image.Rectangle {
	return m.Place.reach(m.Rect(win, dp), win)
}
