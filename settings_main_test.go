package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AhmedAlaa27/gopill/internal/config"
	"github.com/AhmedAlaa27/gopill/internal/hw"
	"github.com/AhmedAlaa27/gopill/internal/ui"
)

func TestPlace(t *testing.T) {
	for pos, want := range map[string]ui.Place{
		"top-left":      {Side: -1},
		"top-center":    {},
		"top-right":     {Side: 1},
		"bottom-left":   {Side: -1, Bottom: true},
		"bottom-center": {Bottom: true},
		"bottom-right":  {Side: 1, Bottom: true},
	} {
		if got := place(config.Config{Position: pos}); got != want {
			t.Errorf("%s: %+v", pos, got)
		}
	}
	got := place(config.Config{Position: "bottom-right", OffsetX: 10, OffsetY: 20})
	if want := (ui.Place{Side: 1, Bottom: true, OffX: 10, Lift: 20}); got != want {
		t.Errorf("offsets: %+v", got)
	}
}

func TestWantedHardwareEvents(t *testing.T) {
	battery, bluetooth := config.Config{Battery: true}, config.Config{Bluetooth: true}
	for k, isBluetooth := range map[hw.Kind]bool{
		hw.PluggedIn: false, hw.Unplugged: false, hw.Low: false, hw.Critical: false, hw.Recovered: false,
		hw.Connected: true, hw.Disconnected: true,
	} {
		if wanted(battery, k) == isBluetooth || wanted(bluetooth, k) != isBluetooth {
			t.Errorf("kind %d: battery %v, bluetooth %v", k, wanted(battery, k), wanted(bluetooth, k))
		}
	}
}

// A restart drops what is on screen, so only a file that loads and says something new may cause one.
func TestChanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cur := config.Default()
	if changed(cur, path) {
		t.Error("no file, and running on the defaults")
	}
	if err := config.Save(path, cur); err != nil {
		t.Fatal(err)
	}
	if changed(cur, path) {
		t.Error("saved unchanged")
	}
	if err := os.WriteFile(path, []byte(`{"media":`), 0o644); err != nil {
		t.Fatal(err)
	}
	cur.Clock = false
	if changed(cur, path) {
		t.Error("broken file")
	}
	if err := config.Save(path, config.Default()); err != nil {
		t.Fatal(err)
	}
	if !changed(cur, path) {
		t.Error("clock switched on")
	}
}

// With the clipboard watcher off nothing else replaces "Reading text…".
func TestReadPeek(t *testing.T) {
	for _, c := range []struct {
		text, msg     string
		clipboard     bool
		title, detail string
		ok            bool
	}{
		{"hi", "", false, "Copied", "hi", true},
		{"hi", "", true, "", "", false},
		{"", "No text found", false, "No text found", "", true},
		{"", "No text found", true, "No text found", "", true},
		{"", "", false, "", "", false},
	} {
		p, ok := readPeek(c.text, c.msg, c.clipboard)
		if ok != c.ok || p.Title != c.title || p.Detail != c.detail || ok && p.Kind != ui.PeekText {
			t.Errorf("%+v: got %+v, %v", c, p, ok)
		}
	}
}

func TestPlaceOnSide(t *testing.T) {
	for pos, want := range map[string]ui.Place{
		"middle-left":  {Side: -1, Middle: true},
		"middle-right": {Side: 1, Middle: true},
	} {
		if got := place(config.Config{Position: pos}); got != want {
			t.Errorf("%s: %+v", pos, got)
		}
	}
}
