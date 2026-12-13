// gopill: a hidden top-centre pill for GNOME (XWayland) showing what's playing.
package main

import (
	"image"
	"image/color"
	"log"
	"os"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/AhmedAlaa27/gopill/internal/xwin"
)

const (
	cardW, cardH = 360, 160 // window size = expanded card (dp)
	stripW       = 220      // hidden state: invisible hover strip on the top edge (px)
	stripH       = 2
	radius       = 18
	animDur      = 0.18 // seconds
)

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
		hover    atomic.Bool
		shaped   image.Rectangle
		prog     float32 // 0 = hidden strip, 1 = card
		last     time.Time
	)
	go func() {
		for h := range x.Hover() {
			hover.Store(h)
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
			var target float32
			if hover.Load() {
				target = 1
			}
			if !last.IsZero() {
				step := float32(e.Now.Sub(last).Seconds()) / animDur
				if prog < target {
					prog = min(prog+step, target)
				} else {
					prog = max(prog-step, target)
				}
			}
			if prog != target {
				last = e.Now
				gtx.Execute(op.InvalidateCmd{})
			} else {
				last = time.Time{} // settled: next animation starts with dt=0, no jump
			}
			strip := image.Rect((e.Size.X-stripW)/2, 0, (e.Size.X+stripW)/2, stripH)
			r := lerpRect(strip, image.Rectangle{Max: e.Size}, 1-cube(1-prog)) // ease-out cubic
			if attached && r != shaped {
				x.SetInput(r)
				shaped = r
			}
			draw(gtx, th, r, prog)
			e.Frame(gtx.Ops)
		}
	}
}

func cube(t float32) float32 { return t * t * t }

func lerpRect(a, b image.Rectangle, t float32) image.Rectangle {
	l := func(x, y int) int { return x + int(float32(y-x)*t+0.5) }
	return image.Rect(l(a.Min.X, b.Min.X), l(a.Min.Y, b.Min.Y), l(a.Max.X, b.Max.X), l(a.Max.Y, b.Max.Y))
}

func draw(gtx layout.Context, th *material.Theme, r image.Rectangle, prog float32) {
	// fade in over the first quarter, so the hidden strip is fully invisible
	bg := color.NRGBA{R: 0x20, G: 0x1e, B: 0x1c, A: uint8(255 * min(1, prog*4))}
	rad := min(gtx.Dp(radius), r.Dy()/2, r.Dx()/2)
	paint.FillShape(gtx.Ops, bg, clip.UniformRRect(r, rad).Op(gtx.Ops))
	if prog < 0.5 {
		return
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	l := material.Body1(th, "Nothing playing")
	l.Color = color.NRGBA{R: 0xf4, G: 0xf0, B: 0xea, A: 0xff}
	layout.Center.Layout(gtx, l.Layout)
}
