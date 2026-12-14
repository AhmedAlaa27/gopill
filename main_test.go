package main

import (
	"errors"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/AhmedAlaa27/gopill/internal/hw"
	"github.com/AhmedAlaa27/gopill/internal/ui"
)

func TestReadResult(t *testing.T) {
	for _, c := range []struct {
		name      string
		r         readDone
		now       uint64
		text, msg string
	}{
		{"text", readDone{3, "hi", nil}, 3, "hi", ""},
		{"blank", readDone{3, "", nil}, 3, "", "No text found"},
		{"failed", readDone{3, "", errors.New("x")}, 3, "", "Couldn't read text"},
		{"newer copy wins", readDone{3, "hi", nil}, 4, "", ""},
		{"newer copy hides failure", readDone{3, "", errors.New("x")}, 4, "", ""},
	} {
		if text, msg := c.r.result(c.now); text != c.text || msg != c.msg {
			t.Errorf("%s: got %q, %q", c.name, text, msg)
		}
	}
}

func TestReadImageMissingFile(t *testing.T) {
	p := ui.Peek{Kind: ui.PeekScreenshot, OpenTarget: filepath.Join(t.TempDir(), "gone.png")}
	if _, err := readImage(p, nil); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want not-exist", err)
	}
}

func TestHwPeek(t *testing.T) {
	for _, c := range []struct {
		ev   hw.Event
		want ui.Peek
	}{
		{hw.Event{Kind: hw.PluggedIn, Percent: 64}, ui.Peek{Kind: ui.PeekCharger, Title: "Charging", Detail: "64%"}},
		{hw.Event{Kind: hw.PluggedIn, Percent: 100}, ui.Peek{Kind: ui.PeekCharger, Title: "Plugged in", Detail: "100%"}},
		{hw.Event{Kind: hw.Unplugged, Percent: 64}, ui.Peek{Kind: ui.PeekBattery, Title: "On battery", Detail: "64%"}},
		{hw.Event{Kind: hw.Low, Percent: 20}, ui.Peek{Kind: ui.PeekBattery, Title: "Battery low", Detail: "20%"}},
		{hw.Event{Kind: hw.Critical, Percent: 5}, ui.Peek{Kind: ui.PeekCritical, Title: "Battery critical", Detail: "5%", Hold: true}},
		{hw.Event{Kind: hw.Connected, Percent: 80, Name: "WH", Audio: true}, ui.Peek{Kind: ui.PeekHeadset, Title: "WH", Detail: "80%"}},
		{hw.Event{Kind: hw.Connected, Percent: -1, Name: "Mouse"}, ui.Peek{Kind: ui.PeekBluetooth, Title: "Mouse", Detail: "Connected"}},
		{hw.Event{Kind: hw.Disconnected, Percent: -1, Name: "WH", Audio: true}, ui.Peek{Kind: ui.PeekHeadset, Title: "WH", Detail: "Disconnected"}},
	} {
		if got := hwPeek(c.ev); got != c.want {
			t.Errorf("%+v: got %+v, want %+v", c.ev, got, c.want)
		}
	}
}
