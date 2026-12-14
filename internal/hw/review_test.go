package hw

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// Charged while suspended: UPower never reports a charger change, only that the warning is over.
func TestCriticalEndsWithoutCharger(t *testing.T) {
	conn := fakeBus(t)
	u := exportUPower(t, conn, true)
	own(t, conn, "org.freedesktop.UPower")
	out := watch(t)
	u.onBattery(true)
	want(t, out, "unplug", Event{Kind: Unplugged, Percent: 64})
	u.percent(5)
	u.warning(4)
	want(t, out, "critical", Event{Kind: Critical, Percent: 5})
	u.percent(80)
	nothing(t, out, "warning not updated yet")
	u.warning(1)
	want(t, out, "charged", Event{Kind: Recovered, Percent: 80})
}

// The charger goes in just as the level turns critical: the alarm must end with the warning.
func TestCriticalTogetherWithCharger(t *testing.T) {
	p, evs := power{present: true, onBattery: true, percent: 6, warning: 1}.next(power{present: true, percent: 5, warning: 2})
	if len(evs) != 2 || evs[0].Kind != PluggedIn || evs[1].Kind != Critical {
		t.Fatalf("got %+v", evs)
	}
	if _, evs = p.next(power{present: true, percent: 5}); len(evs) != 1 || evs[0].Kind != Recovered {
		t.Fatalf("after charging starts: got %+v", evs)
	}
}

func TestForgottenDeviceConnectsAgain(t *testing.T) {
	const dev, path = "org.bluez.Device1", dbus.ObjectPath("/org/bluez/hci0/dev_1")
	conn := fakeBus(t)
	props := map[string]map[string]any{dev: {"Alias": "WH", "Icon": "audio-headset", "Connected": false}}
	h := export(t, conn, path, props)
	own(t, conn, "org.bluez")
	out := watch(t)
	connected := Event{Kind: Connected, Percent: -1, Name: "WH", Audio: true}
	h.SetMust(dev, "Connected", true)
	want(t, out, "connects", connected)

	// Forget: BlueZ removes the object right after the signal, so it can't be read any more.
	if err := conn.Export(nil, path, propsIf); err != nil {
		t.Fatal(err)
	}
	if err := conn.Emit(path, propsIf+".PropertiesChanged", dev,
		map[string]dbus.Variant{"Connected": dbus.MakeVariant(false)}, []string{}); err != nil {
		t.Fatal(err)
	}
	nothing(t, out, "forgotten")
	h = export(t, conn, path, props)
	h.SetMust(dev, "Connected", true)
	want(t, out, "paired again", connected)
}

// A service the user stopped must stay stopped: reading from it would make D-Bus start it.
func TestDoesNotStartServices(t *testing.T) {
	data := t.TempDir()
	started := filepath.Join(data, "started")
	dir := filepath.Join(data, "dbus-1", "services")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	svc := "[D-BUS Service]\nName=org.freedesktop.UPower\nExec=/usr/bin/touch " + started + "\n"
	if err := os.WriteFile(filepath.Join(dir, "upower.service"), []byte(svc), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_DATA_HOME", data)
	fakeBus(t)
	watch(t)
	time.Sleep(300 * time.Millisecond)
	if _, err := os.Stat(started); err == nil {
		t.Fatal("started UPower")
	}
}
