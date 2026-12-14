package ui

import (
	"image"

	"gioui.org/unit"
)

// Place is where on the monitor the pill sits. The zero value is top centre.
type Place struct {
	Side   int // -1 left, 0 centre, 1 right
	Bottom bool
	Middle bool    // halfway down the left or right edge, instead of at the top or bottom
	OffX   int     // px at 100 % scale: away from the chosen side, or right of centre; if Middle, down
	Lift   unit.Dp // extra distance from the edge for the pill and card; the hover strip stays at it
}

// Window is the size the window must have.
func (p Place) Window() (w, h unit.Dp) {
	if p.Middle {
		return WinW + p.Lift, WinH
	}
	return WinW, WinH + p.Lift
}

// Origin is the top-left corner of a window of size win on monitor mon, always fully on it.
func (p Place) Origin(mon image.Rectangle, win image.Point) image.Point {
	room := mon.Size().Sub(win)
	o := mon.Min
	if p.Middle {
		if p.Side > 0 {
			o.X += room.X
		}
		y := room.Y/2 + p.OffX*win.Y/int(WinH)
		o.Y += max(0, min(y, room.Y))
		return o
	}
	off := p.OffX * win.X / int(WinW) // the window's own size tells the scale
	switch p.Side {
	case -1:
		o.X += off
	case 1:
		o.X += room.X - off
	default:
		o.X += room.X/2 + off
	}
	o.X = max(mon.Min.X, min(o.X, mon.Min.X+room.X))
	if p.Bottom {
		o.Y = mon.Max.Y - win.Y
	}
	return o
}

// strip is where hovering opens the pill: at the edge, along it.
func (p Place) strip(win image.Point) image.Rectangle {
	if p.Middle {
		return p.rect(win, stripH, stripW, 0, 0)
	}
	return p.rect(win, stripW, stripH, 0, 0)
}

// rect is a w by h rectangle gap px from the edge the pill sits at, and side px from the window's
// left or right at a corner.
func (p Place) rect(win image.Point, w, h, side, gap int) image.Rectangle {
	x, y := (win.X-w)/2, gap
	if p.Middle {
		side, y = gap, (win.Y-h)/2
	}
	switch p.Side {
	case -1:
		x = side
	case 1:
		x = win.X - w - side
	}
	if p.Bottom {
		y = win.Y - h - gap
	}
	return image.Rect(x, y, x+w, y+h)
}

// reach extends r to the screen edges the pill sits at.
func (p Place) reach(r image.Rectangle, win image.Point) image.Rectangle {
	switch p.Side {
	case -1:
		r.Min.X = 0
	case 1:
		r.Max.X = win.X
	}
	switch {
	case p.Middle:
	case p.Bottom:
		r.Max.Y = win.Y
	default:
		r.Min.Y = 0
	}
	return r
}
