package media

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/AhmedAlaa27/gopill/internal/pic"
)

const (
	prefix   = "org.mpris.MediaPlayer2."
	path     = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	playerIf = "org.mpris.MediaPlayer2.Player"
	maxArt   = 8 << 20
)

// Watch follows all MPRIS players and sends the active player's State whenever it changes
// (State{} when nothing plays). It returns when ctx ends or the bus goes away.
func Watch(ctx context.Context, out chan<- State) error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	defer conn.Close()

	for _, m := range [][]dbus.MatchOption{
		{dbus.WithMatchInterface("org.freedesktop.DBus"), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg0Namespace("org.mpris.MediaPlayer2")},
		{dbus.WithMatchObjectPath(path), dbus.WithMatchInterface("org.freedesktop.DBus.Properties"), dbus.WithMatchMember("PropertiesChanged")},
		{dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(playerIf), dbus.WithMatchMember("Seeked")},
	} {
		if err := conn.AddMatchSignalContext(ctx, m...); err != nil {
			return err
		}
	}
	sigs := make(chan *dbus.Signal, 64)
	conn.Signal(sigs)

	players := map[string]State{}   // well-known name -> state
	owners := map[string][]string{} // unique name (signal sender) -> its well-known names (VLC has two)
	add := func(name string) {
		var owner string
		if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, name).Store(&owner); err != nil {
			return
		}
		if !slices.Contains(owners[owner], name) {
			owners[owner] = append(owners[owner], name) // kept even if GetAll fails: the next PropertiesChanged retries
		}
		var props map[string]dbus.Variant
		if err := conn.Object(name, path).CallWithContext(ctx, "org.freedesktop.DBus.Properties.GetAll", 0, playerIf).Store(&props); err != nil {
			return
		}
		s := State{Player: name, Rate: 1, PosAt: time.Now()}
		if md, ok := props["Metadata"].Value().(map[string]dbus.Variant); ok {
			s.Track = parseMetadata(md)
		}
		if st, ok := props["PlaybackStatus"].Value().(string); ok {
			s.Status = parseStatus(st)
		}
		if r, ok := props["Rate"].Value().(float64); ok && r > 0 {
			s.Rate = r
		}
		if p, ok := props["Position"].Value().(int64); ok {
			s.Pos = time.Duration(p) * time.Microsecond
		}
		players[name] = s
	}
	readPos := func(s *State) {
		v, err := conn.Object(s.Player, path).GetProperty(playerIf + ".Position")
		if p, ok := v.Value().(int64); err == nil && ok {
			s.Pos, s.PosAt = time.Duration(p)*time.Microsecond, time.Now()
		}
	}

	var names []string
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.ListNames", 0).Store(&names); err != nil {
		return err
	}
	for _, n := range names {
		if strings.HasPrefix(n, prefix) {
			add(n)
		}
	}

	var last string
	var sent State
	emit := func() error {
		last = pickActive(players, last)
		s := players[last] // State{} when ""
		if s == sent {
			return nil
		}
		select {
		case out <- s:
			sent = s
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if err := emit(); err != nil {
		return err
	}

	for {
		var sig *dbus.Signal
		select {
		case <-ctx.Done():
			return ctx.Err()
		case sig = <-sigs:
			if sig == nil {
				return errors.New("media: session bus closed")
			}
		}
		switch sig.Name {
		case "org.freedesktop.DBus.NameOwnerChanged":
			var name, old, owner string
			if dbus.Store(sig.Body, &name, &old, &owner) != nil || !strings.HasPrefix(name, prefix) {
				continue
			}
			owners[old] = slices.DeleteFunc(owners[old], func(n string) bool { return n == name })
			if len(owners[old]) == 0 {
				delete(owners, old)
			}
			delete(players, name)
			if owner != "" {
				add(name)
			}
		case "org.freedesktop.DBus.Properties.PropertiesChanged":
			var iface string
			var changed map[string]dbus.Variant
			var invalidated []string
			if dbus.Store(sig.Body, &iface, &changed, &invalidated) != nil || iface != playerIf {
				continue
			}
			for _, name := range owners[sig.Sender] {
				if _, ok := players[name]; !ok {
					add(name) // appeared before its Player interface was ready
				}
				s, ok := players[name]
				if !ok {
					continue
				}
				if md, ok := changed["Metadata"].Value().(map[string]dbus.Variant); ok {
					s.Track = parseMetadata(md)
					readPos(&s) // a new track starts at its own position
				}
				if st, ok := changed["PlaybackStatus"].Value().(string); ok {
					s.Status = parseStatus(st)
					readPos(&s) // Position isn't signalled
				}
				if r, ok := changed["Rate"].Value().(float64); ok && r > 0 {
					s.Rate = r
				}
				players[name] = s
			}
		case playerIf + ".Seeked":
			var p int64
			if dbus.Store(sig.Body, &p) != nil {
				continue
			}
			for _, name := range owners[sig.Sender] {
				if s, ok := players[name]; ok {
					s.Pos, s.PosAt = time.Duration(p)*time.Microsecond, time.Now()
					players[name] = s
				}
			}
		}
		if err := emit(); err != nil {
			return err
		}
	}
}

// Control calls Previous, PlayPause or Next on player.
func Control(player, method string) error {
	switch method {
	case "Previous", "PlayPause", "Next":
	default:
		return fmt.Errorf("media: unknown control %q", method)
	}
	conn, err := dbus.SessionBus()
	if err != nil {
		return err
	}
	return conn.Object(player, path).Call(playerIf+"."+method, 0).Err
}

// SetPosition seeks player to pos in track trackID (MPRIS ignores it for any other track).
func SetPosition(player, trackID string, pos time.Duration) error {
	conn, err := dbus.SessionBus()
	if err != nil {
		return err
	}
	return conn.Object(player, path).Call(playerIf+".SetPosition", 0, dbus.ObjectPath(trackID), pos.Microseconds()).Err
}

// FetchArt loads cover art from a file:// or http(s):// URL.
func FetchArt(ctx context.Context, u string) (image.Image, error) {
	pu, err := url.Parse(u)
	if err != nil {
		return nil, err
	}
	var r io.ReadCloser
	switch pu.Scheme {
	case "file":
		if r, err = os.Open(pu.Path); err != nil {
			return nil, err
		}
	case "http", "https":
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("media: art %s: %s", u, resp.Status)
		}
		r = resp.Body
	default:
		return nil, fmt.Errorf("media: unsupported art URL %q", u)
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, maxArt))
	if err != nil {
		return nil, err
	}
	return pic.Decode(b)
}
