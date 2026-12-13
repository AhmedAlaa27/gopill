package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/unit"
)

var (
	t0  = time.Unix(1000, 0)
	win = image.Pt(360, 160)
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
	m.Tick(at(0))
	if r := m.Rect(win, dp); r != image.Rect(70, 0, 290, 2) {
		t.Fatalf("hidden: %v", r)
	}
	m.Hover(true, at(0))
	m.Tick(at(200 * time.Millisecond))
	if r := m.Rect(win, dp); r != (image.Rectangle{Max: win}) {
		t.Fatalf("card: %v", r)
	}
	m.Hover(false, at(200*time.Millisecond))
	m.ShowPeek(Peek{Kind: PeekText}, at(200*time.Millisecond))
	m.Tick(at(250 * time.Millisecond))
	mid := m.Rect(win, dp)
	if mid == image.Rect(20, 0, 340, 56) || mid == (image.Rectangle{Max: win}) {
		t.Fatalf("mid-animation rect at an endpoint: %v", mid)
	}
	if !m.Tick(at(250 * time.Millisecond)) {
		t.Fatal("Tick must report animating mid-way")
	}
	if m.Tick(at(400 * time.Millisecond)) {
		t.Fatal("Tick must report settled after 180ms")
	}
	if r := m.Rect(win, dp); r != image.Rect(20, 0, 340, 56) {
		t.Fatalf("peek: %v", r)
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
