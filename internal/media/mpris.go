// Package media follows MPRIS players on the session bus.
package media

import (
	"slices"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// Status is MPRIS PlaybackStatus.
type Status int

const (
	Stopped Status = iota
	Paused
	Playing
)

func parseStatus(s string) Status {
	switch s {
	case "Playing":
		return Playing
	case "Paused":
		return Paused
	}
	return Stopped
}

// Track is the useful part of MPRIS Metadata.
type Track struct {
	ID, Title, Artist, Album, ArtURL string // Artist = xesam:artist joined with ", "
	Length                           time.Duration
}

// State is one player's state. Pos was true at PosAt; Position extrapolates it.
type State struct {
	Player string // bus name; "" = nothing playing
	Track  Track
	Status Status
	Pos    time.Duration
	PosAt  time.Time
	Rate   float64
}

// Position is the playback position at now, within [0, Length] (no upper bound if Length is 0).
func (s State) Position(now time.Time) time.Duration {
	p := s.Pos
	if s.Status == Playing {
		p += time.Duration(float64(now.Sub(s.PosAt)) * s.Rate)
	}
	if s.Track.Length > 0 {
		p = min(p, s.Track.Length)
	}
	return max(p, 0)
}

// parseMetadata reads the fields it knows and ignores missing or mistyped ones.
func parseMetadata(md map[string]dbus.Variant) Track {
	str := func(k string) string {
		switch v := md[k].Value().(type) {
		case string:
			return v
		case dbus.ObjectPath:
			return string(v)
		}
		return ""
	}
	var t Track
	t.ID, t.Title, t.Album, t.ArtURL = str("mpris:trackid"), str("xesam:title"), str("xesam:album"), str("mpris:artUrl")
	if a, ok := md["xesam:artist"].Value().([]string); ok {
		t.Artist = strings.Join(a, ", ")
	}
	switch v := md["mpris:length"].Value().(type) { // µs; players disagree on the type
	case int64:
		t.Length = time.Duration(v) * time.Microsecond
	case uint64:
		t.Length = time.Duration(v) * time.Microsecond
	case int32:
		t.Length = time.Duration(v) * time.Microsecond
	}
	return t
}

// pickActive chooses the player to show: a playing one (last if it plays, else lexically
// first), else last if still there, else any with a title. Stopped players without a title
// (e.g. mpris-proxy) are ignored.
func pickActive(players map[string]State, last string) string {
	var names []string
	for n, s := range players {
		if s.Status != Stopped || s.Track.Title != "" {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	if players[last].Status == Playing {
		return last
	}
	for _, n := range names {
		if players[n].Status == Playing {
			return n
		}
	}
	if slices.Contains(names, last) {
		return last
	}
	for _, n := range names {
		if players[n].Track.Title != "" {
			return n
		}
	}
	return ""
}
