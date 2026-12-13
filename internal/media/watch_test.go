package media

import (
	"bufio"
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"
)

// privateBus runs a throwaway session bus for the test, so real players are never touched.
func privateBus(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("dbus-daemon"); err != nil {
		t.Skip("dbus-daemon not installed")
	}
	cmd := exec.Command("dbus-daemon", "--session", "--nofork", "--nopidfile", "--print-address")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	addr, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(addr))
}

// TestOnePlayerTwoNames: VLC owns org.mpris.MediaPlayer2.vlc and ...vlc.instance<pid> on one
// connection. A signal from it must update both names, or the stale one stays "Playing".
func TestOnePlayerTwoNames(t *testing.T) {
	privateBus(t)
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	props, err := prop.Export(conn, path, prop.Map{playerIf: {
		"PlaybackStatus": {Value: "Playing", Emit: prop.EmitTrue},
		"Metadata": {Value: map[string]dbus.Variant{
			"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/t/1")),
			"xesam:title":   dbus.MakeVariant("Song"),
		}, Emit: prop.EmitTrue},
		"Rate":     {Value: 1.0, Emit: prop.EmitTrue},
		"Position": {Value: int64(0), Emit: prop.EmitFalse},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{prefix + "vlc", prefix + "vlc.instance42"} {
		if _, err := conn.RequestName(n, dbus.NameFlagDoNotQueue); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan State, 16)
	go Watch(ctx, out)
	recv := func(within time.Duration) (State, bool) {
		select {
		case s := <-out:
			return s, true
		case <-time.After(within):
			return State{}, false
		}
	}
	if s, ok := recv(2 * time.Second); !ok || s.Status != Playing {
		t.Fatalf("first state %+v, %v", s, ok)
	}

	props.SetMust(playerIf, "PlaybackStatus", "Paused")
	last := State{Status: Playing}
	for {
		s, ok := recv(500 * time.Millisecond)
		if !ok {
			break
		}
		last = s
	}
	if last.Status != Paused {
		t.Fatalf("after pause: %+v (a stale name still reports Playing)", last)
	}
}
