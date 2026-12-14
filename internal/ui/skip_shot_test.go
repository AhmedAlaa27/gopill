package ui

import (
	"testing"
	"time"
)

// GNOME copies each screenshot too. With screenshot pop-ups off that copy must not show either,
// whichever of the two is noticed first.
func TestSkipScreenshotHidesItsCopy(t *testing.T) {
	image, txt := Peek{Kind: PeekImage}, Peek{Kind: PeekText}

	m := NewModel()
	m.SkipScreenshot(at(0))
	m.ShowPeek(image, at(300*time.Millisecond))
	if m.Phase() != Hidden {
		t.Error("file first: the copy showed")
	}
	m.ShowPeek(txt, at(400*time.Millisecond))
	if m.Phase() != Peeking {
		t.Error("other copies must show")
	}

	m = NewModel()
	m.ShowPeek(image, at(0))
	m.SkipScreenshot(at(300 * time.Millisecond))
	if m.Phase() != Hidden {
		t.Error("copy first: it stayed")
	}
	m.ShowPeek(image, at(2*s))
	if m.Phase() != Peeking {
		t.Error("a later image copy must show")
	}
	m.SkipScreenshot(at(4 * s))
	if m.Phase() != Peeking {
		t.Error("an older image copy was hidden")
	}

	m = NewModel()
	m.ShowPeek(txt, at(0))
	m.SkipScreenshot(at(300 * time.Millisecond))
	if m.Phase() != Peeking {
		t.Error("a text pop-up was hidden")
	}
}
