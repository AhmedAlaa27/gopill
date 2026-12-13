package media

import (
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestParseMetadata(t *testing.T) {
	md := map[string]dbus.Variant{
		"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/com/spotify/track/abc")),
		"xesam:title":   dbus.MakeVariant("Song"),
		"xesam:artist":  dbus.MakeVariant([]string{"A", "B"}),
		"xesam:album":   dbus.MakeVariant("Album"),
		"mpris:artUrl":  dbus.MakeVariant("https://i.scdn.co/image/x"),
		"mpris:length":  dbus.MakeVariant(int64(213000000)),
	}
	want := Track{ID: "/com/spotify/track/abc", Title: "Song", Artist: "A, B", Album: "Album",
		ArtURL: "https://i.scdn.co/image/x", Length: 213 * time.Second}
	if got := parseMetadata(md); got != want {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	md["mpris:length"] = dbus.MakeVariant(uint64(1000000)) // Spotify sends uint64
	if got := parseMetadata(md); got.Length != time.Second {
		t.Fatalf("uint64 length: %v", got.Length)
	}
}

func TestParseMetadataMissing(t *testing.T) {
	if got := parseMetadata(map[string]dbus.Variant{}); got != (Track{}) {
		t.Fatalf("empty map: %+v", got)
	}
	md := map[string]dbus.Variant{
		"xesam:title":  dbus.MakeVariant(42),
		"xesam:artist": dbus.MakeVariant("not a list"),
		"mpris:length": dbus.MakeVariant("long"),
	}
	if got := parseMetadata(md); got != (Track{}) {
		t.Fatalf("wrong types: %+v", got)
	}
}

var t0 = time.Unix(1000, 0)

func TestPositionPlaying(t *testing.T) {
	s := State{Status: Playing, Pos: 10 * time.Second, PosAt: t0, Rate: 1, Track: Track{Length: time.Minute}}
	if got := s.Position(t0.Add(5 * time.Second)); got != 15*time.Second {
		t.Fatalf("got %v", got)
	}
}

func TestPositionPaused(t *testing.T) {
	s := State{Status: Paused, Pos: 10 * time.Second, PosAt: t0, Rate: 1, Track: Track{Length: time.Minute}}
	if got := s.Position(t0.Add(5 * time.Second)); got != 10*time.Second {
		t.Fatalf("got %v", got)
	}
}

func TestPositionClamp(t *testing.T) {
	s := State{Status: Playing, Pos: 50 * time.Second, PosAt: t0, Rate: 1, Track: Track{Length: time.Minute}}
	if got := s.Position(t0.Add(time.Hour)); got != time.Minute {
		t.Fatalf("past length: %v", got)
	}
	s.Track.Length = 0
	if got := s.Position(t0.Add(time.Hour)); got != 50*time.Second+time.Hour {
		t.Fatalf("length 0 must not clamp: %v", got)
	}
	s.Pos = -5 * time.Second
	s.Status = Paused
	if got := s.Position(t0); got != 0 {
		t.Fatalf("negative: %v", got)
	}
}

const (
	spotify = "org.mpris.MediaPlayer2.spotify"
	vlc     = "org.mpris.MediaPlayer2.vlc"
	proxy   = "org.mpris.MediaPlayer2.mpris-proxy"
)

func TestPickActivePrefersPlaying(t *testing.T) {
	p := map[string]State{
		spotify: {Status: Paused, Track: Track{Title: "a"}},
		vlc:     {Status: Playing, Track: Track{Title: "b"}},
	}
	if got := pickActive(p, spotify); got != vlc {
		t.Fatalf("got %q", got)
	}
	p[spotify] = State{Status: Playing, Track: Track{Title: "a"}}
	if got := pickActive(p, vlc); got != vlc {
		t.Fatalf("two playing, last playing: %q", got)
	}
	if got := pickActive(p, ""); got != spotify {
		t.Fatalf("two playing, no last: want lexically first, got %q", got)
	}
}

func TestPickActiveKeepsLast(t *testing.T) {
	p := map[string]State{
		spotify: {Status: Paused, Track: Track{Title: "a"}},
		vlc:     {Status: Paused, Track: Track{Title: "b"}},
	}
	if got := pickActive(p, vlc); got != vlc {
		t.Fatalf("got %q", got)
	}
}

func TestPickActiveNone(t *testing.T) {
	if got := pickActive(map[string]State{}, ""); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestPickActiveDropsVanished(t *testing.T) {
	p := map[string]State{proxy: {Status: Stopped}}
	if got := pickActive(p, spotify); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestPickActiveIgnoresProxy(t *testing.T) {
	p := map[string]State{
		proxy:   {Status: Stopped},
		spotify: {Status: Paused, Track: Track{Title: "a"}},
	}
	if got := pickActive(p, proxy); got != spotify {
		t.Fatalf("got %q", got)
	}
}
