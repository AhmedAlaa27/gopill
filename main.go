// gopill: a hidden top-centre pill for GNOME (XWayland) showing what's playing.
package main

import (
	"image"
	"image/color"
	"log"
	"os"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/AhmedAlaa27/gopill/internal/ui"
	"github.com/AhmedAlaa27/gopill/internal/xwin"
)

const (
	cardW, cardH = 360, 160 // window size = expanded card (dp)
	radius       = 18
)

// hoverEvent is the pointer entering (true) or leaving the input region.
type hoverEvent bool

func main() {
	// EGL misdetects the Xlib display as Wayland when WAYLAND_DISPLAY is set and crashes.
	os.Setenv("EGL_PLATFORM", "x11")
	go func() {
		if err := run(); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

func run() error {
	x, err := xwin.Open()
	if err != nil {
		return err
	}
	defer x.Close()

	w := new(app.Window)
	w.Option(app.Title("gopill"), app.Size(unit.Dp(cardW), unit.Dp(cardH)), app.Decorated(false))

	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))

	var (
		ops      op.Ops
		attached bool
		shaped   image.Rectangle
		m        = ui.NewModel()
		events   = make(chan any, 16) // event sources -> UI loop; only the loop touches m
	)
	go func() {
		for h := range x.Hover() {
			events <- hoverEvent(h)
			w.Invalidate()
		}
	}()
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.X11ViewEvent:
			if e.Valid() {
				if err := x.Attach(uint32(e.Window)); err != nil {
					return err
				}
				attached = true
				shaped = image.Rectangle{}
			}
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
		drain:
			for {
				select {
				case ev := <-events:
					switch ev := ev.(type) {
					case hoverEvent:
						m.Hover(bool(ev), e.Now)
					}
				default:
					break drain
				}
			}
			if m.Tick(e.Now) {
				gtx.Execute(op.InvalidateCmd{})
			} else if exp := m.Expiry(); !exp.IsZero() {
				gtx.Execute(op.InvalidateCmd{At: exp})
			}
			r := m.Rect(e.Size, gtx.Dp)
			if attached && r != shaped {
				x.SetInput(r)
				shaped = r
			}
			draw(gtx, th, r, m.Phase() == ui.Card && r.Dy() >= e.Size.Y/2)
			e.Frame(gtx.Ops)
		}
	}
}

func draw(gtx layout.Context, th *material.Theme, r image.Rectangle, label bool) {
	// fade in over the first 14 dp of height, so the 2 px hidden strip is invisible
	a := min(1, max(0, float32(r.Dy()-2)/float32(gtx.Dp(14))))
	bg := color.NRGBA{R: 0x20, G: 0x1e, B: 0x1c, A: uint8(255 * a)}
	rad := min(gtx.Dp(radius), r.Dy()/2, r.Dx()/2)
	paint.FillShape(gtx.Ops, bg, clip.UniformRRect(r, rad).Op(gtx.Ops))
	if !label {
		return
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	l := material.Body1(th, "Nothing playing")
	l.Color = color.NRGBA{R: 0xf4, G: 0xf0, B: 0xea, A: 0xff}
	layout.Center.Layout(gtx, l.Layout)
}
