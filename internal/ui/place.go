package ui

import (
	"image"

	"gioui.org/unit"
)

// Place is where on the monitor the pill sits. The zero value is top centre.
// The window must be WinW by WinH+Lift.
type Place struct {
	Side   int // -1 left, 0 centre, 1 right
	Bottom bool
	OffX   int     // px at 100 % scale: away from the chosen side, or right of centre
	Lift   unit.Dp // extra distance from the edge for the pill and card; the hover strip stays at it
}

// Origin is the top-left corner of a window of size win on monitor mon, always fully on it.
func (p Place) Origin(mon image.Rectangle, win image.Point) image.Point {
	off := p.OffX * win.X / int(WinW) // the window's own size tells the scale
	room := mon.Dx() - win.X
	o := mon.Min
	switch p.Side {
	case -1:
		o.X += off
	case 1:
		o.X += room - off
	default:
		o.X += room/2 + off
	}
	o.X = max(mon.Min.X, min(o.X, mon.Min.X+room))
	if p.Bottom {
		o.Y = mon.Max.Y - win.Y
	}
	return o
}

// rect is a w by h rectangle gap px from the window's top or bottom edge, and side px from its left
// or right unless centred.
func (p Place) rect(win image.Point, w, h, side, gap int) image.Rectangle {
	x, y := (win.X-w)/2, gap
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
	if p.Bottom {
		r.Max.Y = win.Y
	} else {
		r.Min.Y = 0
	}
	return r
}
