package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/unit"
)

var (
	t0  = time.Unix(1000, 0)
	win = image.Pt(388, 390)
	dp  = func(v unit.Dp) int { return int(v) } // scale 1
)

func at(d time.Duration) time.Time { return t0.Add(d) }

const s = time.Second

func TestHoverOpensAndClosesCard(t *testing.T) {
	m := NewModel()
	if m.Phase() != Hidden {
		t.Fatalf("start: %v", m.Phase())
	}
	m.Hover(true, at(0))
	if m.Phase() != Card {
		t.Fatalf("after hover in: %v", m.Phase())
	}
	m.Hover(false, at(s))
	if m.Phase() != Hidden {
		t.Fatalf("after hover out: %v", m.Phase())
	}
}

func TestPeekExpires(t *testing.T) {
	m := NewModel()
	m.ShowPeek(Peek{Kind: PeekText, Title: "Copied"}, at(0))
	m.Tick(at(2900 * time.Millisecond))
	if m.Phase() != Peeking {
		t.Fatalf("+2.9s: %v", m.Phase())
	}
	m.Tick(at(3100 * time.Millisecond))
	if m.Phase() != Hidden {
		t.Fatalf("+3.1s: %v", m.Phase())
	}
}

func TestPeekHoverPausesTimer(t *testing.T) {
	m := NewModel()
	m.ShowPeek(Peek{Kind: PeekText}, at(0))
	m.Hover(true, at(s))
	if m.Phase() != Peeking {
		t.Fatalf("hovering a peek must not open the card: %v", m.Phase())
	}
	m.Tick(at(10 * s))
	if m.Phase() != Peeking {
		t.Fatalf("+10s while hovered: %v", m.Phase())
	}
	m.Hover(false, at(10*s))
	m.Tick(at(12900 * time.Millisecond))
	if m.Phase() != Peeking {
		t.Fatalf("+12.9s: %v", m.Phase())
	}
	m.Tick(at(13100 * time.Millisecond))
	if m.Phase() != Hidden {
		t.Fatalf("+13.1s: %v", m.Phase())
	}
}

func TestPeekDroppedWhileCard(t *testing.T) {
	m := NewModel()
	m.Hover(true, at(0))
	m.ShowPeek(Peek{Kind: PeekText}, at(s))
	if m.Phase() != Card {
		t.Fatalf("peek during card: %v", m.Phase())
	}
	m.Hover(false, at(2*s))
	if m.Phase() != Hidden {
		t.Fatalf("dropped peek must not show later: %v", m.Phase())
	}
}

func TestPeekReplacesAndRestarts(t *testing.T) {
	m := NewModel()
	m.ShowPeek(Peek{Kind: PeekText, Title: "first"}, at(0))
	m.ShowPeek(Peek{Kind: PeekText, Title: "second"}, at(2*s))
	m.Tick(at(4500 * time.Millisecond))
	if m.Phase() != Peeking {
		t.Fatalf("+4.5s: %v", m.Phase())
	}
	if m.Peek().Title != "second" {
		t.Fatalf("title: %q", m.Peek().Title)
	}
}

func TestScreenshotMergesImage(t *testing.T) {
	m := NewModel()
	m.ShowPeek(Peek{Kind: PeekImage}, at(0))
	m.ShowPeek(Peek{Kind: PeekScreenshot, OpenTarget: "/s.png"}, at(500*time.Millisecond))
	if m.Phase() != Peeking || m.Peek().Kind != PeekScreenshot {
		t.Fatalf("phase %v kind %v", m.Phase(), m.Peek().Kind)
	}
}

func TestImageAfterScreenshotDropped(t *testing.T) {
	m := NewModel()
	m.ShowPeek(Peek{Kind: PeekScreenshot, OpenTarget: "/s.png"}, at(0))
	m.ShowPeek(Peek{Kind: PeekImage}, at(500*time.Millisecond))
	if m.Peek().Kind != PeekScreenshot {
		t.Fatalf("kind %v", m.Peek().Kind)
	}
	m.ShowPeek(Peek{Kind: PeekImage}, at(2*s))
	if m.Peek().Kind != PeekImage {
		t.Fatalf("image 2s after screenshot is a new copy: kind %v", m.Peek().Kind)
	}
}

func TestRectEndpoints(t *testing.T) {
	m := NewModel()
	m.SetPlayer(true, at(0))
	m.Tick(at(0))
	if r := m.Rect(win, dp); r != image.Rect(84, 0, 304, 2) {
		t.Fatalf("hidden: %v", r)
	}
	card, peek := image.Rect(24, 8, 364, 358), image.Rect(34, 8, 354, 48)
	m.Hover(true, at(0))
	m.Tick(at(400 * time.Millisecond))
	if r := m.Rect(win, dp); r != card {
		t.Fatalf("card: %v", r)
	}
	m.Hover(false, at(400*time.Millisecond))
	m.ShowPeek(Peek{Kind: PeekText}, at(400*time.Millisecond))
	m.Tick(at(450 * time.Millisecond))
	mid := m.Rect(win, dp)
	if mid == peek || mid == card {
		t.Fatalf("mid-animation rect at an endpoint: %v", mid)
	}
	if !m.Tick(at(450 * time.Millisecond)) {
		t.Fatal("Tick must report animating mid-way")
	}
	if m.Tick(at(800 * time.Millisecond)) {
		t.Fatal("Tick must report settled after 350ms")
	}
	if r := m.Rect(win, dp); r != peek {
		t.Fatalf("peek: %v", r)
	}
}

func TestSpring(t *testing.T) {
	if spring(0) != 0 || spring(1) != 1 {
		t.Fatalf("ends: %v %v", spring(0), spring(1))
	}
	var top float32
	for i := 0; i <= 100; i++ {
		top = max(top, spring(float32(i)/100))
	}
	if top <= 1 || top > 1.03 {
		t.Fatalf("overshoot %v, want barely above 1", top)
	}
}

func TestInputReachesTopEdge(t *testing.T) {
	m := NewModel()
	m.SetPlayer(true, at(0))
	m.Hover(true, at(0))
	m.Tick(at(s))
	if r := m.Input(win, dp); r != image.Rect(24, 0, 364, 358) {
		t.Fatalf("input: %v", r)
	}
}

func TestNoPlayerCardIsSmall(t *testing.T) {
	m := NewModel()
	m.SetPlayer(true, at(0))
	m.Hover(true, at(0))
	m.Tick(at(s))
	m.Rect(win, dp)
	m.SetPlayer(false, at(s)) // player quits while the card is open
	m.Tick(at(s))
	if r := m.Rect(win, dp); r != image.Rect(24, 8, 364, 358) {
		t.Fatalf("must start from the card: %v", r)
	}
	m.Tick(at(2 * s))
	if r := m.Rect(win, dp); r != image.Rect(34, 8, 354, 48) {
		t.Fatalf("no player: %v", r)
	}
}

func TestClosingKeepsContentAndReopensSmoothly(t *testing.T) {
	m := NewModel()
	m.SetPlayer(true, at(0))
	m.Hover(true, at(0))
	m.Tick(at(s))
	m.Rect(win, dp)
	m.Hover(false, at(s))
	mid := at(s + 60*time.Millisecond)
	m.Tick(mid)
	r, a := m.Rect(win, dp), m.Opacity()
	if m.Shown() != Card || a <= 0 || a >= 1 {
		t.Fatalf("closing: shown %v opacity %v", m.Shown(), a)
	}
	m.Hover(true, mid)
	m.Tick(mid)
	if r2, a2 := m.Rect(win, dp), m.Opacity(); r2 != r || a2 != a {
		t.Fatalf("reopen jumped: %v->%v, %v->%v", r, r2, a, a2)
	}
	m.Hover(false, at(2*s))
	m.Tick(at(3 * s))
	if m.Shown() != Hidden || m.Opacity() != 0 {
		t.Fatalf("settled: shown %v opacity %v", m.Shown(), m.Opacity())
	}
}

func TestDismissHidesPeek(t *testing.T) {
	m := NewModel()
	m.ShowPeek(Peek{Kind: PeekScreenshot}, at(0))
	m.Hover(true, at(s))
	m.Dismiss(at(2 * s))
	if m.Phase() != Hidden {
		t.Fatalf("after Dismiss: %v", m.Phase())
	}
	m.Hover(false, at(3*s))
	m.Hover(true, at(4*s))
	if m.Phase() != Card {
		t.Fatalf("hover after dismiss: %v", m.Phase())
	}
	m.Dismiss(at(5 * s)) // only peeks are dismissed
	if m.Phase() != Card {
		t.Fatalf("Dismiss closed the card: %v", m.Phase())
	}
}
