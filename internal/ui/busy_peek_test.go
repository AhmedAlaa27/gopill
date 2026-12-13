package ui

import (
	"testing"
	"time"
)

// A busy peek outlasts the normal timeout, or a slow read looks as if it had stopped.
func TestBusyPeekStaysWhileWorking(t *testing.T) {
	m := NewModel()
	m.ShowPeek(Peek{Kind: PeekText, Busy: true}, at(0))
	m.Tick(at(10 * time.Second))
	if m.Phase() != Peeking {
		t.Fatal("hid after 10 s though still busy")
	}
	m.Tick(at(busyFor))
	if m.Phase() != Hidden {
		t.Fatal("must not stay forever if the work never reports back")
	}
}

func TestBusyPeekStaysAfterPointerLeaves(t *testing.T) {
	m := NewModel()
	m.ShowPeek(Peek{Kind: PeekText, Busy: true}, at(0))
	m.Hover(true, at(time.Second))
	m.Hover(false, at(2*time.Second))
	m.Tick(at(10 * time.Second))
	if m.Phase() != Peeking {
		t.Fatal("hid while still busy")
	}
}
