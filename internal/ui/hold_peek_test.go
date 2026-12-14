package ui

import (
	"testing"
	"time"
)

func shows(t *testing.T, m *Model, title string) {
	t.Helper()
	if m.Phase() != Peeking || m.Peek().Title != title {
		t.Fatalf("phase %v, peek %q; want %q showing", m.Phase(), m.Peek().Title, title)
	}
}

func hidden(t *testing.T, m *Model) {
	t.Helper()
	if m.Phase() != Hidden {
		t.Fatalf("phase %v, peek %q; want hidden", m.Phase(), m.Peek().Title)
	}
}

func holding() *Model {
	m := NewModel()
	m.ShowPeek(Peek{Title: "critical", Hold: true}, at(0))
	return m
}

func TestHoldStays(t *testing.T) {
	m := holding()
	if m.Tick(at(time.Hour)) {
		t.Error("still animating: it would redraw forever")
	}
	if !m.Expiry().IsZero() {
		t.Error("has an expiry")
	}
	shows(t, m, "critical")
}

func TestHoldReturns(t *testing.T) {
	t.Run("after a peek expires", func(t *testing.T) {
		m := holding()
		m.ShowPeek(Peek{Title: "copied"}, at(time.Second))
		shows(t, m, "copied")
		m.Tick(at(4 * time.Second))
		shows(t, m, "critical")
		m.Tick(at(time.Hour))
		shows(t, m, "critical")
	})
	t.Run("after a peek is dismissed", func(t *testing.T) {
		m := holding()
		m.ShowPeek(Peek{Title: "copied"}, at(time.Second))
		m.Dismiss(at(2 * time.Second))
		shows(t, m, "critical")
	})
	t.Run("after the card closes", func(t *testing.T) {
		m := NewModel()
		m.Hover(true, at(0))
		m.ShowPeek(Peek{Title: "critical", Hold: true}, at(time.Second))
		if m.Phase() != Card {
			t.Fatal("replaced the open card")
		}
		m.Hover(false, at(2*time.Second))
		shows(t, m, "critical")
	})
}

func TestHoverEndsHold(t *testing.T) {
	m := holding()
	m.Hover(true, at(time.Second))
	m.Hover(false, at(2*time.Second))
	shows(t, m, "critical")
	m.Tick(at(5 * time.Second))
	hidden(t, m)
	m.ShowPeek(Peek{Title: "copied"}, at(6*time.Second))
	m.Tick(at(9 * time.Second))
	hidden(t, m)
}

func TestHoverEndsHoldUnderPointer(t *testing.T) {
	m := NewModel()
	m.ShowPeek(Peek{Title: "copied"}, at(0))
	m.Hover(true, at(time.Second))
	m.ShowPeek(Peek{Title: "critical", Hold: true}, at(2*time.Second))
	m.Hover(false, at(3*time.Second))
	shows(t, m, "critical")
	m.Tick(at(6 * time.Second))
	hidden(t, m)
}

func TestRelease(t *testing.T) {
	m := holding()
	m.Release(at(time.Second))
	hidden(t, m)
}

func TestReleaseWhileCovered(t *testing.T) {
	m := holding()
	m.ShowPeek(Peek{Title: "copied"}, at(time.Second))
	m.Release(at(2 * time.Second))
	shows(t, m, "copied")
	m.Tick(at(4 * time.Second))
	hidden(t, m)
}
