// Package xwin makes Gio's X11 window behave as a dock on the primary monitor: window type, position,
// input shape and hover, all over a separate xgb connection.
package xwin

import (
	"image"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/randr"
	"github.com/jezek/xgb/shape"
	"github.com/jezek/xgb/xproto"
)

// Conn is our own X connection. Event masks are per client, so selecting Enter/Leave
// here doesn't disturb Gio's connection.
type Conn struct {
	x     *xgb.Conn
	win   xproto.Window
	hover chan bool
}

// Open connects to the X server and starts reading hover events.
func Open() (*Conn, error) {
	x, err := xgb.NewConn()
	if err != nil {
		return nil, err
	}
	if err := shape.Init(x); err != nil {
		x.Close()
		return nil, err
	}
	c := &Conn{x: x, hover: make(chan bool)}
	go c.loop()
	return c, nil
}

// loop turns Enter/Leave into hover values. Gio's X11 backend never selects
// LeaveWindowMask, so hover has to come from here.
func (c *Conn) loop() {
	defer close(c.hover)
	for {
		ev, err := c.x.WaitForEvent()
		if ev == nil && err == nil {
			return // connection closed
		}
		switch e := ev.(type) {
		case xproto.EnterNotifyEvent:
			c.hover <- true
		case xproto.LeaveNotifyEvent:
			if e.Detail != xproto.NotifyDetailInferior {
				c.hover <- false
			}
		}
	}
}

// Hover yields true when the pointer enters the window's input region, false when it leaves.
// It is closed when the connection closes.
func (c *Conn) Hover() <-chan bool { return c.hover }

// Attach re-maps win as a dock (mutter keeps docks above everything, out of the taskbar and
// Alt+Tab, and honours their position), moves it and selects Enter/Leave. at gets the primary
// monitor and the window's size, and returns where its top-left corner goes.
func (c *Conn) Attach(win uint32, at func(mon image.Rectangle, size image.Point) image.Point) error {
	c.win = xproto.Window(win)
	atom := func(name string) (xproto.Atom, error) {
		r, err := xproto.InternAtom(c.x, false, uint16(len(name)), name).Reply()
		if err != nil {
			return 0, err
		}
		return r.Atom, nil
	}
	set := func(prop string, vals ...string) error {
		p, err := atom(prop)
		if err != nil {
			return err
		}
		data := make([]byte, 4*len(vals))
		for i, v := range vals {
			a, err := atom(v)
			if err != nil {
				return err
			}
			xgb.Put32(data[4*i:], uint32(a))
		}
		return xproto.ChangePropertyChecked(c.x, xproto.PropModeReplace, c.win, p, xproto.AtomAtom, 32, uint32(len(vals)), data).Check()
	}

	// ponytail: unmap/map so the WM re-reads the type; racy per ICCCM, works on mutter
	xproto.UnmapWindow(c.x, c.win)
	if err := set("_NET_WM_WINDOW_TYPE", "_NET_WM_WINDOW_TYPE_DOCK"); err != nil {
		return err
	}
	if err := set("_NET_WM_STATE", "_NET_WM_STATE_ABOVE", "_NET_WM_STATE_STICKY", "_NET_WM_STATE_SKIP_TASKBAR", "_NET_WM_STATE_SKIP_PAGER"); err != nil {
		return err
	}
	xproto.MapWindow(c.x, c.win)

	g, err := xproto.GetGeometry(c.x, xproto.Drawable(c.win)).Reply()
	if err != nil {
		return err
	}
	pos := at(c.monitor(), image.Pt(int(g.Width), int(g.Height)))
	xproto.ConfigureWindow(c.x, c.win, xproto.ConfigWindowX|xproto.ConfigWindowY,
		[]uint32{uint32(pos.X), uint32(pos.Y)})
	return xproto.ChangeWindowAttributesChecked(c.x, c.win, xproto.CwEventMask,
		[]uint32{xproto.EventMaskEnterWindow | xproto.EventMaskLeaveWindow}).Check()
}

// monitor is the primary monitor, or the whole screen if there is none.
func (c *Conn) monitor() image.Rectangle {
	scr := xproto.Setup(c.x).DefaultScreen(c.x)
	all := image.Rect(0, 0, int(scr.WidthInPixels), int(scr.HeightInPixels))
	if err := randr.Init(c.x); err != nil {
		return all
	}
	res, err := randr.GetScreenResourcesCurrent(c.x, scr.Root).Reply()
	if err != nil {
		return all
	}
	prim, err := randr.GetOutputPrimary(c.x, scr.Root).Reply()
	if err != nil || prim.Output == 0 {
		return all
	}
	out, err := randr.GetOutputInfo(c.x, prim.Output, res.ConfigTimestamp).Reply()
	if err != nil || out.Crtc == 0 {
		return all
	}
	m, err := randr.GetCrtcInfo(c.x, out.Crtc, res.ConfigTimestamp).Reply()
	if err != nil || m.Width == 0 {
		return all
	}
	return image.Rect(int(m.X), int(m.Y), int(m.X)+int(m.Width), int(m.Y)+int(m.Height))
}

// SetInput limits where the window takes the mouse to rs; outside them clicks fall through.
// Drawing is untouched: the ARGB window draws its own alpha.
func (c *Conn) SetInput(rs ...image.Rectangle) {
	var xs []xproto.Rectangle
	for _, r := range rs {
		xs = append(xs, xproto.Rectangle{X: int16(r.Min.X), Y: int16(r.Min.Y), Width: uint16(r.Dx()), Height: uint16(r.Dy())})
	}
	shape.Rectangles(c.x, shape.SoSet, shape.SkInput, xproto.ClipOrderingUnsorted, c.win, 0, 0, xs)
}

// Close closes the connection; Hover's channel closes after.
func (c *Conn) Close() { c.x.Close() }
