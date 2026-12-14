package hw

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

// fakeBus runs a private bus as the system bus, so the real UPower and BlueZ are never touched.
func fakeBus(t *testing.T) *dbus.Conn {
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
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", strings.TrimSpace(addr))
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func own(t *testing.T, conn *dbus.Conn, name string) {
	t.Helper()
	if _, err := conn.RequestName(name, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
}

func export(t *testing.T, conn *dbus.Conn, path dbus.ObjectPath, m map[string]map[string]any) *prop.Properties {
	t.Helper()
	pm := prop.Map{}
	for iface, ps := range m {
		pm[iface] = map[string]*prop.Prop{}
		for k, v := range ps {
			pm[iface][k] = &prop.Prop{Value: v, Emit: prop.EmitTrue}
		}
	}
	p, err := prop.Export(conn, path, pm)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// upower is a fake UPower on AC at 64 %.
type upower struct{ daemon, display *prop.Properties }

func exportUPower(t *testing.T, conn *dbus.Conn, present bool) upower {
	return upower{
		export(t, conn, "/org/freedesktop/UPower", map[string]map[string]any{
			"org.freedesktop.UPower": {"OnBattery": false}}),
		export(t, conn, "/org/freedesktop/UPower/devices/DisplayDevice", map[string]map[string]any{
			"org.freedesktop.UPower.Device": {"IsPresent": present, "Percentage": 64.0, "WarningLevel": uint32(1)}}),
	}
}

func (u upower) onBattery(v bool) { u.daemon.SetMust("org.freedesktop.UPower", "OnBattery", v) }
func (u upower) percent(v float64) {
	u.display.SetMust("org.freedesktop.UPower.Device", "Percentage", v)
}
func (u upower) warning(v uint32) {
	u.display.SetMust("org.freedesktop.UPower.Device", "WarningLevel", v)
}

func watch(t *testing.T) <-chan Event {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	out, done := make(chan Event, 8), make(chan struct{})
	go func() { Watch(ctx, out); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	time.Sleep(200 * time.Millisecond) // let Watch subscribe
	return out
}

func want(t *testing.T, out <-chan Event, step string, w Event) {
	t.Helper()
	select {
	case got := <-out:
		if got != w {
			t.Fatalf("%s: got %+v, want %+v", step, got, w)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("%s: no event, want %+v", step, w)
	}
}

func nothing(t *testing.T, out <-chan Event, step string) {
	t.Helper()
	select {
	case got := <-out:
		t.Fatalf("%s: got %+v, want nothing", step, got)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestPowerEvents(t *testing.T) {
	conn := fakeBus(t)
	u := exportUPower(t, conn, true)
	own(t, conn, "org.freedesktop.UPower")
	out := watch(t)
	nothing(t, out, "start")
	u.onBattery(true)
	want(t, out, "unplug", Event{Kind: Unplugged, Percent: 64})
	u.percent(19.6)
	u.warning(3)
	want(t, out, "low", Event{Kind: Low, Percent: 20})
	u.percent(18)
	nothing(t, out, "still low")
	u.percent(5)
	u.warning(4)
	want(t, out, "critical", Event{Kind: Critical, Percent: 5})
	u.warning(5)
	nothing(t, out, "still critical")
	u.onBattery(false)
	u.warning(1)
	want(t, out, "plug in", Event{Kind: PluggedIn, Percent: 5})
	nothing(t, out, "end")
}

func TestPowerEventsWithoutBattery(t *testing.T) {
	conn := fakeBus(t)
	u := exportUPower(t, conn, false)
	own(t, conn, "org.freedesktop.UPower")
	out := watch(t)
	u.onBattery(true)
	nothing(t, out, "no battery")
}

func TestServiceStartsLate(t *testing.T) {
	conn := fakeBus(t)
	out := watch(t)
	u := exportUPower(t, conn, true)
	u.onBattery(true)
	u.warning(3)
	own(t, conn, "org.freedesktop.UPower")
	nothing(t, out, "UPower appears")
	u.onBattery(false)
	want(t, out, "plug in", Event{Kind: PluggedIn, Percent: 64})
}

func TestBluetoothEvents(t *testing.T) {
	const dev, bat = "org.bluez.Device1", "org.bluez.Battery1"
	conn := fakeBus(t)
	device := func(id, alias, icon string, level int) *prop.Properties {
		m := map[string]map[string]any{dev: {"Alias": alias, "Icon": icon, "Connected": false}}
		if level >= 0 {
			m[bat] = map[string]any{"Percentage": byte(level)}
		}
		return export(t, conn, dbus.ObjectPath("/org/bluez/hci0/dev_"+id), m)
	}
	headset := device("1", "WH", "audio-headset", -1)
	mouse := device("2", "Mouse", "input-mouse", 55)
	phone := device("3", "Phone", "phone", -1)
	own(t, conn, "org.bluez")
	out := watch(t) // without UPower: Bluetooth must still work

	headset.SetMust(dev, "Connected", true)
	want(t, out, "headset connects", Event{Kind: Connected, Percent: -1, Name: "WH", Audio: true})
	headset = export(t, conn, "/org/bluez/hci0/dev_1", map[string]map[string]any{
		dev: {"Alias": "WH", "Icon": "audio-headset", "Connected": true},
		bat: {"Percentage": byte(80)},
	})
	added := func() {
		if err := conn.Emit("/", "org.freedesktop.DBus.ObjectManager.InterfacesAdded", dbus.ObjectPath("/org/bluez/hci0/dev_1"),
			map[string]map[string]dbus.Variant{bat: {"Percentage": dbus.MakeVariant(byte(80))}}); err != nil {
			t.Fatal(err)
		}
	}
	added()
	want(t, out, "level arrives", Event{Kind: Connected, Percent: 80, Name: "WH", Audio: true})
	added()
	nothing(t, out, "same level again")
	headset.SetMust(dev, "Connected", false)
	want(t, out, "headset disconnects", Event{Kind: Disconnected, Percent: -1, Name: "WH", Audio: true})

	mouse.SetMust(dev, "Connected", true)
	want(t, out, "mouse connects", Event{Kind: Connected, Percent: 55, Name: "Mouse"})

	phone.SetMust(dev, "Connected", true)
	phone.SetMust(dev, "Connected", false)
	nothing(t, out, "phone")

	if err := conn.Emit("/org/bluez/hci0/dev_gone", "org.freedesktop.DBus.Properties.PropertiesChanged", dev,
		map[string]dbus.Variant{"Connected": dbus.MakeVariant(false)}, []string{}); err != nil {
		t.Fatal(err)
	}
	nothing(t, out, "removed device")
}
