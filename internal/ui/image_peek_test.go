package ui

import "testing"

func TestHasImage(t *testing.T) {
	for kind, want := range map[PeekKind]bool{PeekTrack: false, PeekText: false, PeekImage: true, PeekScreenshot: true} {
		if got := (Peek{Kind: kind}).HasImage(); got != want {
			t.Errorf("kind %d: got %v", kind, got)
		}
	}
}
