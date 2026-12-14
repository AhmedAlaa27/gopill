// Package hw reports charger, battery and Bluetooth changes from UPower and BlueZ.
package hw

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// Kind is what changed.
type Kind int

const (
	PluggedIn Kind = iota
	Unplugged
	Low
	Critical
	Connected
	Disconnected
	Recovered // no longer critical, though the charger didn't go in since: charged while suspended
)

// Event is one change. Percent is -1 when unknown; Name and Audio are set for Bluetooth only.
type Event struct {
	Kind    Kind
	Percent int
	Name    string
	Audio   bool
}

const (
	upowerName  = "org.freedesktop.UPower"
	upowerPath  = dbus.ObjectPath("/org/freedesktop/UPower")
	displayPath = upowerPath + "/devices/DisplayDevice" // all batteries as one
	bluezName   = "org.bluez"
	deviceIf    = "org.bluez.Device1"
	batteryIf   = "org.bluez.Battery1"
	propsIf     = "org.freedesktop.DBus.Properties"
	managerIf   = "org.freedesktop.DBus.ObjectManager"
)

// Watch sends an Event for every change, none for the state it starts in. Either service may be
// missing or start later. It returns when ctx ends or the bus goes away.
func Watch(ctx context.Context, out chan<- Event) error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return err
	}
	defer conn.Close()

	changed := []dbus.MatchOption{dbus.WithMatchInterface(propsIf), dbus.WithMatchMember("PropertiesChanged")}
	for _, m := range [][]dbus.MatchOption{
		append([]dbus.MatchOption{dbus.WithMatchSender(upowerName), dbus.WithMatchObjectPath(upowerPath)}, changed...),
		append([]dbus.MatchOption{dbus.WithMatchSender(upowerName), dbus.WithMatchObjectPath(displayPath)}, changed...),
		append([]dbus.MatchOption{dbus.WithMatchSender(bluezName), dbus.WithMatchArg(0, deviceIf)}, changed...),
		{dbus.WithMatchSender(bluezName), dbus.WithMatchInterface(managerIf), dbus.WithMatchMember("InterfacesAdded")},
		{dbus.WithMatchInterface("org.freedesktop.DBus"), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, upowerName)},
	} {
		if err := conn.AddMatchSignalContext(ctx, m...); err != nil {
			return err
		}
	}
	sigs := make(chan *dbus.Signal, 64)
	conn.Signal(sigs)

	pow, known := readPower(ctx, conn)
	noLevel := map[dbus.ObjectPath]bool{} // connected devices announced without a battery level
	for {
		var sig *dbus.Signal
		select {
		case <-ctx.Done():
			return ctx.Err()
		case sig = <-sigs:
			if sig == nil {
				return errors.New("hw: system bus closed")
			}
		}
		var evs []Event
		if dev, level, ok := deviceOf(sig); ok {
			if level && !noLevel[dev] {
				continue // not news: the level was shown, or the device connected long ago
			}
			ev, ok := readDevice(ctx, conn, dev)
			noLevel[dev] = ok && ev.Kind == Connected && ev.Percent < 0
			if ok {
				evs = append(evs, ev)
			}
		} else if sig.Path == upowerPath || sig.Path == displayPath || sig.Name == "org.freedesktop.DBus.NameOwnerChanged" {
			if p, ok := readPower(ctx, conn); ok {
				if known {
					p, evs = pow.next(p)
				}
				pow, known = p, true
			}
		}
		for _, ev := range evs {
			select {
			case out <- ev:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
}

// power is one reading of UPower; warning is 0, 1 (low) or 2 (critical).
type power struct {
	onBattery, present bool
	percent, warning   int
	alarm              bool // Critical was sent and nothing has ended it yet
}

// next returns q, the reading after p, with its alarm set, and what happened in between.
func (p power) next(q power) (_ power, evs []Event) {
	if !p.present || !q.present {
		return q, nil
	}
	q.alarm = p.alarm
	if q.onBattery != p.onBattery {
		k := PluggedIn
		if q.onBattery {
			k = Unplugged
		} else {
			q.alarm = false
		}
		evs = append(evs, Event{Kind: k, Percent: q.percent})
	}
	if q.warning > p.warning {
		k := Low
		if q.warning == 2 {
			k, q.alarm = Critical, true
		}
		evs = append(evs, Event{Kind: k, Percent: q.percent})
	}
	if q.alarm && q.warning < 2 {
		q.alarm = false
		evs = append(evs, Event{Kind: Recovered, Percent: q.percent})
	}
	return q, evs
}

func readPower(ctx context.Context, conn *dbus.Conn) (p power, ok bool) {
	daemon, err := getAll(ctx, conn, upowerName, upowerPath, upowerName)
	if err != nil {
		return p, false
	}
	bat, err := getAll(ctx, conn, upowerName, displayPath, upowerName+".Device")
	if err != nil {
		return p, false
	}
	p.onBattery, _ = daemon["OnBattery"].Value().(bool)
	p.present, _ = bat["IsPresent"].Value().(bool)
	pct, _ := bat["Percentage"].Value().(float64)
	p.percent = int(math.Round(pct))
	switch w, _ := bat["WarningLevel"].Value().(uint32); w {
	case 3: // UP_DEVICE_LEVEL_LOW
		p.warning = 1
	case 4, 5: // CRITICAL, ACTION
		p.warning = 2
	}
	return p, true
}

// deviceOf is the Bluetooth device whose connection changed or, if level, whose battery level appeared.
func deviceOf(sig *dbus.Signal) (dev dbus.ObjectPath, level, ok bool) {
	switch sig.Name {
	case propsIf + ".PropertiesChanged":
		var iface string
		var changed map[string]dbus.Variant
		var invalidated []string
		if dbus.Store(sig.Body, &iface, &changed, &invalidated) != nil || iface != deviceIf {
			return "", false, false
		}
		_, ok = changed["Connected"]
		return sig.Path, false, ok
	case managerIf + ".InterfacesAdded":
		var added map[string]map[string]dbus.Variant
		if dbus.Store(sig.Body, &dev, &added) != nil {
			return "", false, false
		}
		_, ok = added[batteryIf]
		return dev, true, ok
	}
	return "", false, false
}

// readDevice is a device's current state as an Event; false if it is gone or a phone.
func readDevice(ctx context.Context, conn *dbus.Conn, path dbus.ObjectPath) (Event, bool) {
	dev, err := getAll(ctx, conn, bluezName, path, deviceIf)
	if err != nil {
		return Event{}, false
	}
	icon, _ := dev["Icon"].Value().(string)
	if icon == "phone" { // phones reconnect by themselves all day
		return Event{}, false
	}
	ev := Event{Kind: Disconnected, Percent: -1, Audio: strings.HasPrefix(icon, "audio-")}
	ev.Name, _ = dev["Alias"].Value().(string)
	if on, _ := dev["Connected"].Value().(bool); on {
		ev.Kind = Connected
		if bat, err := getAll(ctx, conn, bluezName, path, batteryIf); err == nil {
			if p, ok := bat["Percentage"].Value().(byte); ok {
				ev.Percent = int(p)
			}
		}
	}
	return ev, true
}

func getAll(ctx context.Context, conn *dbus.Conn, dest string, path dbus.ObjectPath, iface string) (props map[string]dbus.Variant, err error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second) // a hung service must not block the other one
	defer cancel()
	// NoAutoStart: a service the user stopped stays stopped.
	err = conn.Object(dest, path).CallWithContext(ctx, propsIf+".GetAll", dbus.FlagNoAutoStart, iface).Store(&props)
	return props, err
}
